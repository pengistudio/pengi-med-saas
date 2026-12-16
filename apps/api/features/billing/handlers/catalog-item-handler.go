package billing_handlers

import (
	"net/http"
	"pengi-med-saas/core/tenantdb"
	"strconv"
	"strings"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	billing_dto "pengi-med-saas/features/billing/dto"
	billing_models "pengi-med-saas/features/billing/models"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type CatalogItemHandler struct {
	db     *gorm.DB
	logger *zap.Logger
}

func NewCatalogItemHandler(db *gorm.DB, logger *zap.Logger) *CatalogItemHandler {
	return &CatalogItemHandler{db: db, logger: logger}
}

func (h *CatalogItemHandler) CreateCatalogItem(c *gin.Context) envelope.Response {
	tenantID, exists := c.Get("tenant_id")
	if !exists {
		return envelope.ErrorResponse(http.StatusUnauthorized, "error.unauthorized", core_errors.ErrTenantNotFound)
	}
	db := tenantdb.For(c, h.db)

	var dto billing_dto.CreateCatalogItemDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		h.logger.Error("Failed to bind CreateCatalogItem DTO", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrBillingInvalidRequest)
	}

	if !validSKU(dto.SKU) {
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.catalog-item.error.sku_too_long", core_errors.ErrBillingSkuTooLong)
	}
	item := &billing_models.CatalogItem{
		TenantID:  tenantID.(uint),
		Name:      dto.Name,
		SKU:       strings.TrimSpace(dto.SKU),
		UnitPrice: dto.UnitPrice,
	}

	if dto.Description != nil {
		item.Description = *dto.Description
	}
	taxFields := catalogTaxFields{dto.Tax, dto.TaxCode, dto.TaxPercentageCode, dto.IceTax, dto.IceTaxCode, dto.IceTaxPercentageCode}
	if err := taxFields.applyTo(item); err != nil {
		h.logger.Warn("Invalid catalog item tax", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "billing.catalog-item.error.invalid_tax", core_errors.ErrBillingInvalidTax)
	}

	if err := db.Create(item).Error; err != nil {
		h.logger.Error("Failed to create CatalogItem", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	return envelope.SuccessResponse(item, "billing.catalog-item.create.success")
}

func (h *CatalogItemHandler) GetAllCatalogItems(c *gin.Context) envelope.Response {
	db := tenantdb.For(c, h.db)

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	search := c.Query("search")
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	baseQuery := db.Model(&billing_models.CatalogItem{})
	if search != "" {
		like := "%" + search + "%"
		baseQuery = baseQuery.Where("name ILIKE ? OR sku ILIKE ?", like, like)
	}

	var total int64
	if err := baseQuery.Count(&total).Error; err != nil {
		h.logger.Error("Failed to count catalog items", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	var items []billing_models.CatalogItem
	if err := baseQuery.Order("name ASC").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
		h.logger.Error("Failed to fetch catalog items", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	return envelope.PagedSuccessResponse(items, int(total), page, limit, "billing.catalog-items.fetch.success")
}

func (h *CatalogItemHandler) GetCatalogItemByID(c *gin.Context) envelope.Response {
	db := tenantdb.For(c, h.db)
	itemID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrBillingInvalidRequest)
	}

	var item billing_models.CatalogItem
	if err := db.First(&item, itemID).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrBillingProductNotFound)
	}

	return envelope.SuccessResponse(item, "billing.catalog-item.fetch.success")
}

func (h *CatalogItemHandler) UpdateCatalogItem(c *gin.Context) envelope.Response {
	db := tenantdb.For(c, h.db)
	itemID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrBillingInvalidRequest)
	}

	var dto billing_dto.UpdateCatalogItemDTO
	if err := c.ShouldBindJSON(&dto); err != nil {
		h.logger.Error("Failed to bind UpdateCatalogItem DTO", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrBillingInvalidRequest)
	}

	var item billing_models.CatalogItem
	if err := db.First(&item, itemID).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrBillingProductNotFound)
	}

	if dto.Name != nil {
		item.Name = *dto.Name
	}
	if dto.SKU != nil {
		if !validSKU(*dto.SKU) {
			return envelope.ErrorResponse(http.StatusBadRequest, "billing.catalog-item.error.sku_too_long", core_errors.ErrBillingSkuTooLong)
		}
		item.SKU = strings.TrimSpace(*dto.SKU)
	}
	if dto.Description != nil {
		item.Description = *dto.Description
	}
	if dto.UnitPrice != nil {
		item.UnitPrice = *dto.UnitPrice
	}
	taxFields := catalogTaxFields{dto.Tax, dto.TaxCode, dto.TaxPercentageCode, dto.IceTax, dto.IceTaxCode, dto.IceTaxPercentageCode}
	if taxFields.any() {
		// Unsent fields keep their stored value; the result is re-derived.
		merged := taxFields.over(item)
		if err := merged.applyTo(&item); err != nil {
			h.logger.Warn("Invalid catalog item tax", zap.Error(err))
			return envelope.ErrorResponse(http.StatusBadRequest, "billing.catalog-item.error.invalid_tax", core_errors.ErrBillingInvalidTax)
		}
	}

	if err := db.Save(&item).Error; err != nil {
		h.logger.Error("Failed to update CatalogItem", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	return envelope.SuccessResponse(item, "billing.catalog-item.update.success")
}

func (h *CatalogItemHandler) DeleteCatalogItem(c *gin.Context) envelope.Response {
	db := tenantdb.For(c, h.db)
	itemID, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrBillingInvalidRequest)
	}

	var item billing_models.CatalogItem
	if err := db.First(&item, itemID).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrBillingProductNotFound)
	}

	if err := db.Delete(&item).Error; err != nil {
		h.logger.Error("Failed to delete CatalogItem", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	return envelope.SuccessResponse(item, "billing.catalog-item.delete.success")
}
