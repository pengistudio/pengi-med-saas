package company_handlers

import (
	"fmt"
	"math"
	"net/http"
	"pengi-med-saas/core/config"
	"pengi-med-saas/core/tenantdb"
	"time"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/utils"
	company_models "pengi-med-saas/features/companies/models"
	company_services "pengi-med-saas/features/companies/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// paymentStatusSource reads a payment's status from the payment gateway.
type paymentStatusSource interface {
	GetPayment(paymentID string) (*utils.DlocalPayment, error)
}

func gatewayPayment(p *utils.DlocalPayment) company_services.GatewayPayment {
	return company_services.GatewayPayment{Status: p.Status, OrderID: p.OrderID, Amount: p.Amount, Currency: p.Currency}
}

type CompanyPaymentHandler struct {
	db      *gorm.DB
	logger  *zap.Logger
	dlocal  *utils.DlocalClient
	gateway paymentStatusSource
}

func NewCompanyPaymentHandler(db *gorm.DB, logger *zap.Logger) *CompanyPaymentHandler {
	client := utils.NewDlocalClient()
	return &CompanyPaymentHandler{
		db:      db,
		logger:  logger,
		dlocal:  client,
		gateway: client,
	}
}

// ── DTOs ────────────────────────────────────────────────────────────────────

type PaySubscriptionRequest struct {
	PlanCode string `json:"plan_code"`
	Months   int    `json:"months"`
}

type PaySubscriptionResponse struct {
	CheckoutURL string  `json:"checkout_url"`
	OrderID     string  `json:"order_id"`
	Amount      float64 `json:"amount"`
	Free        bool    `json:"free"`
	SwitchType  string  `json:"switch_type"` // "paid" | "immediate" | "deferred"
}

type PricingOptionResponse struct {
	Months int     `json:"months"`
	Price  float64 `json:"price"`
}

type PlanOptionResponse struct {
	Code            string                  `json:"code"`
	Name            string                  `json:"name"`
	Tier            int                     `json:"tier"`
	Price           float64                 `json:"price"`
	EnabledFeatures map[string]interface{}  `json:"enabled_features"`
	Pricings        []PricingOptionResponse `json:"pricings"`
}

type SubscriptionDetailResponse struct {
	PlanName          string     `json:"plan_name"`
	PlanCode          string     `json:"plan_code"`
	PlanTier          int        `json:"plan_tier"`
	Status            string     `json:"status"`
	ExpiresAt         time.Time  `json:"expires_at"`
	DaysLeft          int        `json:"days_left"`
	Amount            float64    `json:"amount"`
	LastPaymentAmount float64    `json:"last_payment_amount"`
	LastPaymentMonths int        `json:"last_payment_months"`
	NextPlanCode      string     `json:"next_plan_code"`
	PlanChangeAt      *time.Time `json:"plan_change_at"`
	// NextPlanPaid: the pending change was paid for and can't be cancelled.
	NextPlanPaid bool `json:"next_plan_paid"`
}

// ── Helpers ──────────────────────────────────────────────────────────────────

// checkAndApplyPendingPlanChange applies a deferred plan change if its scheduled date has passed.
// Returns true if a change was applied (caller should reload sub.Plan).
func checkAndApplyPendingPlanChange(db *gorm.DB, logger *zap.Logger, sub *company_models.Subscription, company *company_models.Company) bool {
	if sub.NextPlanCode == "" || sub.PlanChangeAt == nil {
		return false
	}
	if time.Now().Before(*sub.PlanChangeAt) {
		return false
	}
	newCode := sub.NextPlanCode
	sub.PlanCode = newCode
	sub.NextPlanCode = ""
	sub.PlanChangeAt = nil
	sub.NextPlanPaid = false
	db.Model(company).Update("plan_code", newCode)
	saveSubscription(db, sub)
	logger.Info("Applied deferred plan change", zap.Uint("subscription_id", sub.ID), zap.String("plan_code", newCode))
	return true
}

// saveSubscription saves sub's own columns only. A plain Save with sub.Plan
// preloaded re-saves the belongs-to association and sets plan_code back from
// sub.Plan.Code, undoing plan changes (and next_plan_code with them).
func saveSubscription(db *gorm.DB, sub *company_models.Subscription) error {
	return db.Omit(clause.Associations).Save(sub).Error
}

// resolvePriceAndMonths returns the amount and billing months for a plan+months combo.
// Falls back to plan.Price * months if no specific pricing entry exists.
func resolvePriceAndMonths(plan company_models.Plan, months int) (float64, int) {
	if months <= 0 {
		months = 1
	}
	for _, p := range plan.Pricings {
		if p.Months == months {
			return p.Price, months
		}
	}
	// No specific pricing entry — multiply base monthly price
	return plan.Price * float64(months), months
}

// ── Handlers ─────────────────────────────────────────────────────────────────

func (h *CompanyPaymentHandler) GetAvailablePlans(c *gin.Context) envelope.Response {
	var plans []company_models.Plan
	if err := h.db.Preload("Pricings").Where("can_renew = ?", true).Find(&plans).Error; err != nil {
		h.logger.Error("failed to fetch plans", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "subscription.plans.fetch.error", core_errors.ErrInternal)
	}

	result := make([]PlanOptionResponse, 0, len(plans))
	for _, p := range plans {
		var ef map[string]interface{}
		if p.Properties != nil {
			ef, _ = p.Properties["enabled_features"].(map[string]interface{})
		}
		pricings := make([]PricingOptionResponse, 0, len(p.Pricings))
		for _, pr := range p.Pricings {
			pricings = append(pricings, PricingOptionResponse{Months: pr.Months, Price: pr.Price})
		}
		result = append(result, PlanOptionResponse{
			Code:            p.Code,
			Name:            p.Name,
			Tier:            p.Tier,
			Price:           p.Price,
			EnabledFeatures: ef,
			Pricings:        pricings,
		})
	}

	return envelope.SuccessResponse(result, "subscription.plans.fetch.success")
}

func (h *CompanyPaymentHandler) PaySubscription(c *gin.Context) envelope.Response {

	var company company_models.Company
	if err := tenantdb.For(c, h.db).First(&company).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "company.not_found", core_errors.ErrCompanyNotFound)
	}

	var sub company_models.Subscription
	if err := h.db.Preload("Plan.Pricings").Where("company_id = ?", company.ID).Order("expires_at DESC").First(&sub).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "company.subscription.not_found", core_errors.ErrBackofficeSubscriptionNotFound)
	}

	// A deferred change whose date has passed becomes the current plan first.
	if checkAndApplyPendingPlanChange(h.db, h.logger, &sub, &company) {
		h.db.Preload("Plan.Pricings").First(&sub, sub.ID)
	}

	var req PaySubscriptionRequest
	_ = c.ShouldBindJSON(&req)

	// With a paid change pending, the months after PlanChangeAt are already
	// bought on NextPlanCode. The only thing left to buy is more months of
	// that plan; any other switch or a current-plan renewal would need two
	// changes in a row, which the subscription can't hold.
	if sub.NextPlanPaid && sub.NextPlanCode != "" && (req.PlanCode != sub.NextPlanCode || req.Months <= 0) {
		return envelope.ErrorResponse(http.StatusConflict, "subscription.plan.change_already_paid", core_errors.ErrSubscriptionPlanChangePaid)
	}

	isPlanChange := req.PlanCode != "" && req.PlanCode != sub.PlanCode

	targetPlan := sub.Plan
	if isPlanChange {
		// Only plans offered for sale (can_renew, as in GetAvailablePlans) can
		// be switched to; a trial or retired plan can't.
		var newPlan company_models.Plan
		if err := h.db.Preload("Pricings").Where("code = ? AND can_renew = ?", req.PlanCode, true).First(&newPlan).Error; err != nil {
			return envelope.ErrorResponse(http.StatusBadRequest, "subscription.plan.not_found", core_errors.ErrBackofficePlanNotFound)
		}
		targetPlan = newPlan
	}

	// ── Plan switching logic (price-based) ───────────────────────────────────
	if isPlanChange {
		isActive := sub.ExpiresAt.After(time.Now())

		if targetPlan.Price == 0 {
			// Free plan — immediate switch at no cost
			sub.PlanCode = targetPlan.Code
			sub.NextPlanCode = ""
			sub.PlanChangeAt = nil
			sub.NextPlanPaid = false
			h.db.Model(&company).Update("plan_code", targetPlan.Code)
			saveSubscription(h.db, &sub)
			h.logger.Info("Free plan switch applied immediately",
				zap.Uint("subscription_id", sub.ID),
				zap.String("to", targetPlan.Code))
			return envelope.SuccessResponse(PaySubscriptionResponse{
				Free:       true,
				SwitchType: "immediate",
			}, "company.payment.switch.free")
		}

		if targetPlan.Price < sub.Plan.Price && isActive && req.Months <= 0 {
			// Cheaper plan while active and no explicit months — deferred to period end
			planChangeAt := sub.ExpiresAt
			sub.NextPlanCode = targetPlan.Code
			sub.PlanChangeAt = &planChangeAt
			sub.NextPlanPaid = false // requested, not bought: can be cancelled
			saveSubscription(h.db, &sub)
			h.logger.Info("Plan downgrade deferred",
				zap.Uint("subscription_id", sub.ID),
				zap.String("from", sub.PlanCode),
				zap.String("to", targetPlan.Code))
			return envelope.SuccessResponse(PaySubscriptionResponse{
				Free:       true,
				SwitchType: "deferred",
			}, "company.payment.switch.deferred")
		}

		if targetPlan.Price > sub.Plan.Price && sub.Plan.Price > 0 && isActive {
			// More expensive plan — charge pro-rated difference (only when the
			// current plan is paid and still running). An expired subscription
			// has nothing to prorate: it falls through to a full paid renewal on
			// the target plan, never a free switch.
			daysLeft := time.Until(sub.ExpiresAt).Hours() / 24
			if daysLeft < 0 {
				daysLeft = 0
			}
			prorationAmount := math.Round((targetPlan.Price-sub.Plan.Price)*daysLeft/30.0*100) / 100
			if prorationAmount < 1.00 {
				// Proration below $1 — treat as free immediate switch
				sub.PlanCode = targetPlan.Code
				sub.NextPlanCode = ""
				sub.PlanChangeAt = nil
				sub.NextPlanPaid = false
				h.db.Model(&company).Update("plan_code", targetPlan.Code)
				saveSubscription(h.db, &sub)
				return envelope.SuccessResponse(PaySubscriptionResponse{
					Free:       true,
					SwitchType: "immediate",
				}, "company.payment.switch.free")
			}

			// Create dlocal payment for proration only (months=0 signals upgrade)
			orderID := uuid.New().String()
			dlocalResp, err := h.dlocal.CreatePayment(utils.DlocalCreatePaymentRequest{
				Amount:          prorationAmount,
				Currency:        "USD",
				OrderID:         orderID,
				Description:     fmt.Sprintf("Upgrade a %s - prorrateo", targetPlan.Name),
				NotificationURL: config.Get().DLocalNotificationURL,
				SuccessURL:      config.Get().AppURL + "/subscription?status=success",
			})
			if err != nil {
				h.logger.Error("Failed to create dlocal upgrade payment", zap.Error(err))
				return envelope.ErrorResponse(http.StatusInternalServerError, "company.payment.create.error", core_errors.ErrBackofficePaymentCreateFailed)
			}

			h.db.Model(&company_models.SubscriptionPayment{}).
				Where("company_id = ? AND status = ?", company.ID, "pending").
				Update("status", "cancelled")

			basisExpiresAt := sub.ExpiresAt
			payment := company_models.SubscriptionPayment{
				CompanyID:       company.ID,
				SubscriptionID:  sub.ID,
				DlocalPaymentID: dlocalResp.ID,
				OrderID:         orderID,
				Amount:          prorationAmount,
				Currency:        "USD",
				Status:          "pending",
				CheckoutURL:     dlocalResp.URL(),
				TargetPlanCode:  targetPlan.Code,
				Months:          0, // 0 = upgrade proration, no period extension
				// What the amount was priced from: if the subscription changes
				// before this is paid, SettlePayment sends it to review.
				BasisPlanCode:  sub.PlanCode,
				BasisExpiresAt: &basisExpiresAt,
			}
			if err := h.db.Create(&payment).Error; err != nil {
				h.logger.Error("Failed to save upgrade payment", zap.Error(err))
				return envelope.ErrorResponse(http.StatusInternalServerError, "company.payment.create.error", core_errors.ErrBackofficePaymentCreateFailed)
			}

			return envelope.SuccessResponse(PaySubscriptionResponse{
				CheckoutURL: dlocalResp.URL(),
				OrderID:     orderID,
				Amount:      prorationAmount,
				Free:        false,
				SwitchType:  "paid",
			}, "company.payment.initiate.success")
		}
		// Same-price plan or downgrade-now (months > 0): falls through to paid renewal below
	}

	// ── Same-plan renewal ──────────────────────────────────────────────────────
	amount, months := resolvePriceAndMonths(targetPlan, req.Months)

	orderID := uuid.New().String()
	dlocalResp, err := h.dlocal.CreatePayment(utils.DlocalCreatePaymentRequest{
		Amount:          amount,
		Currency:        "USD",
		OrderID:         orderID,
		Description:     fmt.Sprintf("Suscripción Pengi - %s (%d mes(es))", targetPlan.Name, months),
		NotificationURL: config.Get().DLocalNotificationURL,
		SuccessURL:      config.Get().AppURL + "/subscription?status=success",
	})
	if err != nil {
		h.logger.Error("Failed to create dlocal payment", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "company.payment.create.error", core_errors.ErrBackofficePaymentCreateFailed)
	}

	h.db.Model(&company_models.SubscriptionPayment{}).
		Where("company_id = ? AND status = ?", company.ID, "pending").
		Update("status", "cancelled")

	payment := company_models.SubscriptionPayment{
		CompanyID:       company.ID,
		SubscriptionID:  sub.ID,
		DlocalPaymentID: dlocalResp.ID,
		OrderID:         orderID,
		Amount:          amount,
		Currency:        "USD",
		Status:          "pending",
		CheckoutURL:     dlocalResp.URL(),
		TargetPlanCode:  targetPlan.Code,
		Months:          months,
	}
	if err := h.db.Create(&payment).Error; err != nil {
		h.logger.Error("Failed to save subscription payment", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "company.payment.create.error", core_errors.ErrBackofficePaymentCreateFailed)
	}

	return envelope.SuccessResponse(PaySubscriptionResponse{
		CheckoutURL: dlocalResp.URL(),
		OrderID:     orderID,
		Amount:      amount,
		Free:        false,
		SwitchType:  "paid",
	}, "company.payment.initiate.success")
}

func (h *CompanyPaymentHandler) ConfirmPayment(c *gin.Context) envelope.Response {

	var company company_models.Company
	if err := tenantdb.For(c, h.db).First(&company).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "company.not_found", core_errors.ErrCompanyNotFound)
	}

	var payment company_models.SubscriptionPayment
	if err := h.db.Where("company_id = ? AND status = ?", company.ID, "pending").
		Order("created_at DESC").First(&payment).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "company.payment.pending.not_found", core_errors.ErrBackofficePaymentNotFound)
	}

	// Coming back from checkout proves nothing: ask the gateway whether this
	// payment was paid. Without a gateway ID there is nothing to verify.
	if payment.DlocalPaymentID == "" {
		h.logger.Warn("Confirm payment: pending payment without gateway id", zap.Uint("payment_id", payment.ID))
		return envelope.ErrorResponse(http.StatusConflict, "company.payment.confirm.not_paid", core_errors.ErrBackofficePaymentNotPaid)
	}
	gw, err := h.gateway.GetPayment(payment.DlocalPaymentID)
	if err != nil {
		h.logger.Error("Confirm payment: gateway lookup failed", zap.Uint("payment_id", payment.ID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadGateway, "company.payment.confirm.gateway_error", core_errors.ErrBackofficePaymentGateway)
	}
	// The payment row was found within this tenant's company; settling reads
	// it and its subscription/company by ID, which is system-level work.
	// SettlePayment requires the gateway's order, amount and currency to match.
	outcome, err := company_services.SettlePayment(tenantdb.System(h.db), h.logger, payment.ID, gatewayPayment(gw))
	if err != nil {
		h.logger.Error("Failed to confirm payment", zap.Uint("payment_id", payment.ID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "company.payment.confirm.error", core_errors.ErrBackofficePaymentCreateFailed)
	}

	switch outcome {
	case company_services.SettleApplied, company_services.SettleAlreadyPaid:
		return envelope.SuccessResponse(nil, "company.payment.confirm.success")
	case company_services.SettleNotPaid:
		return envelope.ErrorResponse(http.StatusConflict, "company.payment.confirm.not_paid", core_errors.ErrBackofficePaymentNotPaid)
	case company_services.SettleReview:
		return envelope.ErrorResponse(http.StatusConflict, "company.payment.confirm.review", core_errors.ErrBackofficePaymentInReview)
	default:
		// Still pending at the gateway: the webhook applies it once it is paid.
		return envelope.SuccessResponse(nil, "company.payment.confirm.pending")
	}
}

func (h *CompanyPaymentHandler) GetMySubscription(c *gin.Context) envelope.Response {

	var company company_models.Company
	if err := tenantdb.For(c, h.db).First(&company).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "company.not_found", core_errors.ErrCompanyNotFound)
	}

	var sub company_models.Subscription
	if err := h.db.Preload("Plan").Where("company_id = ?", company.ID).Order("expires_at DESC").First(&sub).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "company.subscription.not_found", core_errors.ErrBackofficeSubscriptionNotFound)
	}

	if checkAndApplyPendingPlanChange(h.db, h.logger, &sub, &company) {
		h.db.Preload("Plan").First(&sub, sub.ID)
	}

	daysLeft := int(time.Until(sub.ExpiresAt).Hours() / 24)

	lastPaymentAmount := sub.Plan.Price
	lastPaymentMonths := 1
	var lastPayment company_models.SubscriptionPayment
	if err := h.db.Where("company_id = ? AND status = ?", company.ID, "paid").
		Order("created_at DESC").First(&lastPayment).Error; err == nil {
		lastPaymentAmount = lastPayment.Amount
		if lastPayment.Months > 0 {
			lastPaymentMonths = lastPayment.Months
		}
	}

	return envelope.SuccessResponse(SubscriptionDetailResponse{
		PlanName:          sub.Plan.Name,
		PlanCode:          sub.Plan.Code,
		PlanTier:          sub.Plan.Tier,
		Status:            sub.Status,
		ExpiresAt:         sub.ExpiresAt,
		DaysLeft:          daysLeft,
		Amount:            sub.Plan.Price,
		LastPaymentAmount: lastPaymentAmount,
		LastPaymentMonths: lastPaymentMonths,
		NextPlanCode:      sub.NextPlanCode,
		PlanChangeAt:      sub.PlanChangeAt,
		NextPlanPaid:      sub.NextPlanPaid,
	}, "company.subscription.fetch.success")
}

func (h *CompanyPaymentHandler) CancelPlanChange(c *gin.Context) envelope.Response {

	var company company_models.Company
	if err := tenantdb.For(c, h.db).First(&company).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "company.not_found", core_errors.ErrCompanyNotFound)
	}

	var sub company_models.Subscription
	if err := h.db.Where("company_id = ?", company.ID).Order("expires_at DESC").First(&sub).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "company.subscription.not_found", core_errors.ErrBackofficeSubscriptionNotFound)
	}

	if sub.NextPlanCode == "" {
		return envelope.ErrorResponse(http.StatusBadRequest, "subscription.plan.no_pending_change", core_errors.ErrInvalidRequest)
	}
	// Months of the next plan were paid at its (lower) price: cancelling would
	// leave the dearer current plan running through them.
	if sub.NextPlanPaid {
		return envelope.ErrorResponse(http.StatusConflict, "subscription.plan.change_already_paid", core_errors.ErrSubscriptionPlanChangePaid)
	}

	sub.NextPlanCode = ""
	sub.PlanChangeAt = nil
	if err := saveSubscription(h.db, &sub); err != nil {
		h.logger.Error("Failed to cancel plan change", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "subscription.plan.cancel_change_error", core_errors.ErrInternal)
	}

	h.logger.Info("Plan change cancelled", zap.Uint("subscription_id", sub.ID))
	return envelope.SuccessResponse(nil, "subscription.plan.cancel_change_success")
}

func (h *CompanyPaymentHandler) GetSubscriptionPayments(c *gin.Context) envelope.Response {

	var company company_models.Company
	if err := tenantdb.For(c, h.db).First(&company).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "company.not_found", core_errors.ErrCompanyNotFound)
	}

	h.db.Model(&company_models.SubscriptionPayment{}).
		Where("company_id = ? AND status = ? AND created_at < ?", company.ID, "pending", time.Now().Add(-24*time.Hour)).
		Update("status", "cancelled")

	var payments []company_models.SubscriptionPayment
	if err := h.db.Where("company_id = ?", company.ID).Order("created_at DESC").Find(&payments).Error; err != nil {
		return envelope.ErrorResponse(http.StatusInternalServerError, "company.subscription.payments.fetch.error", core_errors.ErrInternal)
	}

	return envelope.SuccessResponse(payments, "company.subscription.payments.fetch.success")
}
