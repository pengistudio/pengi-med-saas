package backoffice_handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"pengi-med-saas/core/config"
	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/tenantdb"
	"pengi-med-saas/core/utils"
	company_models "pengi-med-saas/features/companies/models"
	company_services "pengi-med-saas/features/companies/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// resolvePriceFromPricings returns the price for the given months from plan pricings.
// Falls back to plan.Price * months if no specific pricing entry exists.
func resolvePriceFromPricings(plan company_models.Plan, months int) float64 {
	if months <= 0 {
		months = 1
	}
	for _, p := range plan.Pricings {
		if p.Months == months {
			return p.Price
		}
	}
	return plan.Price * float64(months)
}

// dlocalNotifications verifies and resolves dLocal Go notifications.
type dlocalNotifications interface {
	NotificationConfigured() bool
	VerifyNotificationSignature(authorization string, body []byte) bool
	GetPayment(paymentID string) (*utils.DlocalPayment, error)
}

type BackofficePaymentHandler struct {
	db      *gorm.DB
	logger  *zap.Logger
	dlocal  *utils.DlocalClient
	gateway dlocalNotifications
}

func NewBackofficePaymentHandler(db *gorm.DB, logger *zap.Logger) *BackofficePaymentHandler {
	client := utils.NewDlocalClient()
	return &BackofficePaymentHandler{
		db:      tenantdb.System(db),
		logger:  logger,
		dlocal:  client,
		gateway: client,
	}
}

// ── DTOs ─────────────────────────────────────────────────────────────────────

type GeneratePaymentsRequest struct {
	SubscriptionIDs []uint `json:"subscription_ids" binding:"required"`
}

type GeneratePaymentResult struct {
	SubscriptionID uint    `json:"subscription_id"`
	CompanyName    string  `json:"company_name"`
	Amount         float64 `json:"amount"`
	CheckoutURL    string  `json:"checkout_url"`
	Status         string  `json:"status"`
}

// DlocalWebhookPayload is a dLocal Go payment notification: only the payment
// ID (https://docs.dlocalgo.com/integration-api/get-started/notifications.md).
// Anything else in the body is ignored; the status is read from the gateway.
type DlocalWebhookPayload struct {
	PaymentID string `json:"payment_id"`
	ID        string `json:"id"`
}

// ── Handlers ─────────────────────────────────────────────────────────────────

func (h *BackofficePaymentHandler) GeneratePayments(c *gin.Context) envelope.Response {
	var req GeneratePaymentsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "backoffice.payment.request.invalid", core_errors.ErrBackofficeInvalidRequest)
	}

	results := make([]GeneratePaymentResult, 0, len(req.SubscriptionIDs))

	for _, subID := range req.SubscriptionIDs {
		var sub company_models.Subscription
		if err := h.db.Preload("Plan.Pricings").Preload("Company").First(&sub, subID).Error; err != nil {
			h.logger.Warn("Subscription not found, skipping", zap.Uint("subscription_id", subID))
			continue
		}

		// Default to 1 month for backoffice-generated payments
		months := 1
		amount := resolvePriceFromPricings(sub.Plan, months)

		orderID := uuid.New().String()

		dlocalResp, err := h.dlocal.CreatePayment(utils.DlocalCreatePaymentRequest{
			Amount:          amount,
			Currency:        "USD",
			OrderID:         orderID,
			Description:     fmt.Sprintf("Suscripción Pengi - %s (%d mes(es))", sub.Plan.Name, months),
			NotificationURL: config.Get().DLocalNotificationURL,
			SuccessURL:      config.Get().AppURL + "/subscription?status=success",
		})
		if err != nil {
			h.logger.Error("Failed to create dlocal payment", zap.Uint("subscription_id", subID), zap.Error(err))
			continue
		}

		checkoutURL := dlocalResp.URL()

		payment := company_models.SubscriptionPayment{
			CompanyID:       sub.CompanyID,
			SubscriptionID:  sub.ID,
			DlocalPaymentID: dlocalResp.ID,
			OrderID:         orderID,
			Amount:          amount,
			Currency:        "USD",
			Status:          "pending",
			CheckoutURL:     checkoutURL,
			TargetPlanCode:  sub.PlanCode,
			Months:          months,
		}
		if err := h.db.Create(&payment).Error; err != nil {
			h.logger.Error("Failed to save payment", zap.Uint("subscription_id", subID), zap.Error(err))
			continue
		}

		results = append(results, GeneratePaymentResult{
			SubscriptionID: sub.ID,
			CompanyName:    sub.Company.LegalName,
			Amount:         amount,
			CheckoutURL:    checkoutURL,
			Status:         "pending",
		})
	}

	return envelope.SuccessResponse(results, "backoffice.payment.generate.success")
}

func (h *BackofficePaymentHandler) GetPayments(c *gin.Context) envelope.Response {
	query := h.db.Preload("Subscription.Plan")

	if companyID := c.Query("company_id"); companyID != "" {
		query = query.Where("company_id = ?", companyID)
	}
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	var payments []company_models.SubscriptionPayment
	if err := query.Find(&payments).Error; err != nil {
		h.logger.Error("Failed to fetch payments", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "backoffice.payment.fetch.error", core_errors.ErrInternal)
	}

	return envelope.SuccessResponse(payments, "backoffice.payment.fetch.success")
}

const maxDlocalWebhookBody = 64 << 10

func (h *BackofficePaymentHandler) HandleDlocalWebhook(c *gin.Context) envelope.Response {
	// A notification only names a payment: a few hundred bytes.
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxDlocalWebhookBody))
	if err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "backoffice.webhook.body.read.error", core_errors.ErrInvalidRequest)
	}

	// Without credentials nothing can be verified: refuse instead of checking
	// an HMAC keyed with an empty secret (which anyone can compute). A non-200
	// makes dLocal Go retry, so notifications are processed once configured.
	if !h.gateway.NotificationConfigured() {
		h.logger.Error("dlocal webhook received but DLOCAL_API_KEY / DLOCAL_SECRET are not configured")
		return envelope.ErrorResponse(http.StatusServiceUnavailable, "backoffice.webhook.not_configured", core_errors.ErrBackofficeWebhookNotConfigured)
	}
	if !h.gateway.VerifyNotificationSignature(c.GetHeader("Authorization"), body) {
		h.logger.Warn("Invalid dlocal webhook signature")
		return envelope.ErrorResponse(http.StatusUnauthorized, "backoffice.webhook.signature.invalid", core_errors.ErrBackofficeWebhookInvalidSig)
	}

	var payload DlocalWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "backoffice.webhook.payload.invalid", core_errors.ErrInvalidRequest)
	}
	paymentID := payload.PaymentID
	if paymentID == "" {
		paymentID = payload.ID
	}
	if paymentID == "" {
		return envelope.ErrorResponse(http.StatusBadRequest, "backoffice.webhook.payload.invalid", core_errors.ErrInvalidRequest)
	}

	// The body only names the payment; its status comes from the gateway.
	gw, err := h.gateway.GetPayment(paymentID)
	if err != nil {
		h.logger.Error("dlocal webhook: gateway lookup failed", zap.String("dlocal_payment_id", paymentID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadGateway, "company.payment.confirm.gateway_error", core_errors.ErrBackofficePaymentGateway)
	}

	var payment company_models.SubscriptionPayment
	query := h.db.Where("dlocal_payment_id = ?", paymentID)
	if gw.OrderID != "" {
		query = h.db.Where("dlocal_payment_id = ? OR order_id = ?", paymentID, gw.OrderID)
	}
	if err := query.First(&payment).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "backoffice.payment.not_found", core_errors.ErrBackofficePaymentNotFound)
	}
	if payment.DlocalPaymentID == "" {
		h.db.Model(&payment).Update("dlocal_payment_id", paymentID)
	}

	// SettlePayment requires the gateway's order, amount and currency to match;
	// a paid mismatch is recorded as "review" (logged), never applied.
	gwPayment := company_services.GatewayPayment{Status: gw.Status, OrderID: gw.OrderID, Amount: gw.Amount, Currency: gw.Currency}
	if _, err := company_services.SettlePayment(h.db, h.logger, payment.ID, gwPayment); err != nil {
		h.logger.Error("dlocal webhook: failed to settle payment", zap.Uint("payment_id", payment.ID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	return envelope.SuccessResponse(nil, "backoffice.payment.webhook.processed")
}
