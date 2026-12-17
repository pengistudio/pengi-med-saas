package company_services

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	company_models "pengi-med-saas/features/companies/models"

	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// now is the clock; tests replace it.
var now = time.Now

// Gateway statuses of a dLocal Go payment.
const (
	GatewayStatusPending   = "PENDING"
	GatewayStatusPaid      = "PAID"
	GatewayStatusRejected  = "REJECTED"
	GatewayStatusCancelled = "CANCELLED"
	GatewayStatusExpired   = "EXPIRED"
)

// SettleOutcome is what SettlePayment did with a gateway status.
type SettleOutcome int

const (
	// SettlePending: the gateway has not decided yet; nothing changed.
	SettlePending SettleOutcome = iota
	// SettleApplied: this call marked the payment paid and extended the subscription.
	SettleApplied
	// SettleAlreadyPaid: the payment was already paid; nothing applied twice.
	SettleAlreadyPaid
	// SettleNotPaid: the gateway rejected, cancelled or expired the payment.
	SettleNotPaid
	// SettleReview: the gateway says paid but it was not applied (see
	// company_models.PaymentStatusReview); it is recorded for the backoffice.
	SettleReview
)

// Review reasons stored on SubscriptionPayment.ReviewReason.
const (
	ReviewGatewayMismatch = "gateway_mismatch" // order, amount or currency differ
	ReviewStaleUpgrade    = "stale_upgrade"    // proration priced on an outdated subscription
)

// GatewayPayment is a payment as the gateway reports it.
type GatewayPayment struct {
	Status   string
	OrderID  string
	Amount   float64
	Currency string
}

// matches reports whether the gateway payment is this payment: same order,
// same amount (to the cent) and same currency. Empty values never match.
func (g GatewayPayment) matches(p company_models.SubscriptionPayment) bool {
	return g.OrderID != "" && g.OrderID == p.OrderID &&
		g.Currency != "" && strings.EqualFold(g.Currency, p.Currency) &&
		math.Abs(g.Amount-p.Amount) < 0.005
}

// staleUpgrade reports whether an upgrade proration (Months == 0) no longer
// fits the subscription: it was superseded (not pending), or the plan or
// expiry it was priced from changed. Without the basis it is stale too.
func staleUpgrade(p company_models.SubscriptionPayment, sub company_models.Subscription) bool {
	if p.Months != 0 {
		return false
	}
	return p.Status != "pending" ||
		p.BasisExpiresAt == nil || p.BasisPlanCode == "" ||
		p.BasisPlanCode != sub.PlanCode ||
		p.BasisExpiresAt.Unix() != sub.ExpiresAt.Unix()
}

// SettlePayment records what the payment gateway reports for a
// SubscriptionPayment. Only call it with data read from the gateway itself
// (never sent by the browser or the notification body).
//
// PAID is applied exactly once: the payment row is locked inside a
// transaction and only a row not yet paid/in review is applied, so a return
// from checkout and a webhook arriving at the same time (or a repeated
// webhook) extend the subscription only once. A paid payment never goes back
// to another status. A paid payment that doesn't match (order, amount,
// currency) or a stale upgrade proration is not applied: it is marked
// "review" with a reason and logged, so the money is not silently dropped.
func SettlePayment(db *gorm.DB, logger *zap.Logger, paymentID uint, gw GatewayPayment) (SettleOutcome, error) {
	status := strings.ToUpper(strings.TrimSpace(gw.Status))
	switch status {
	case GatewayStatusPaid:
		outcome := SettleAlreadyPaid
		err := db.Transaction(func(tx *gorm.DB) error {
			var payment company_models.SubscriptionPayment
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&payment, paymentID).Error; err != nil {
				return err
			}
			switch payment.Status {
			case "paid":
				return nil // someone else already applied it
			case company_models.PaymentStatusReview:
				outcome = SettleReview
				return nil
			}

			flag := func(reason string) error {
				logger.Error("Paid subscription payment needs review: not applied",
					zap.Uint("payment_id", payment.ID), zap.String("reason", reason),
					zap.String("order_id", payment.OrderID), zap.String("gateway_order_id", gw.OrderID),
					zap.Float64("amount", payment.Amount), zap.Float64("gateway_amount", gw.Amount),
					zap.String("currency", payment.Currency), zap.String("gateway_currency", gw.Currency))
				outcome = SettleReview
				return tx.Model(&payment).Updates(map[string]any{
					"status": company_models.PaymentStatusReview, "review_reason": reason,
				}).Error
			}
			if !gw.matches(payment) {
				return flag(ReviewGatewayMismatch)
			}

			// Lock the subscription: two different payments of the same clinic
			// must not read the same expiry and both extend from it.
			var sub company_models.Subscription
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&sub, payment.SubscriptionID).Error; err != nil {
				return fmt.Errorf("subscription %d: %w", payment.SubscriptionID, err)
			}
			var company company_models.Company
			if err := tx.First(&company, sub.CompanyID).Error; err != nil {
				return fmt.Errorf("company %d: %w", sub.CompanyID, err)
			}
			// A change whose date already passed (not yet applied by a read of
			// the subscription) is the current plan now: apply it first, so a
			// late payment neither postpones it nor is priced on the old plan.
			// Committed even if this payment then goes to review.
			if err := applyDuePlanChange(tx, logger, &sub, &company); err != nil {
				return err
			}
			// After the due change: a proration priced on the old plan is stale.
			if staleUpgrade(payment, sub) {
				return flag(ReviewStaleUpgrade)
			}
			if err := tx.Model(&payment).Update("status", "paid").Error; err != nil {
				return err
			}
			if err := tx.Where("code = ?", sub.PlanCode).First(&sub.Plan).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if err := ApplyPaidSubscription(tx, logger, &sub, &company, &payment); err != nil {
				return err
			}
			outcome = SettleApplied
			return nil
		})
		if err != nil {
			return SettlePending, err
		}
		return outcome, nil

	case GatewayStatusRejected, GatewayStatusCancelled, GatewayStatusExpired:
		res := db.Model(&company_models.SubscriptionPayment{}).
			Where("id = ? AND status NOT IN ?", paymentID, []string{"paid", company_models.PaymentStatusReview}).
			Update("status", strings.ToLower(status))
		if res.Error != nil {
			return SettlePending, res.Error
		}
		if res.RowsAffected == 0 {
			return SettleAlreadyPaid, nil
		}
		return SettleNotPaid, nil

	default:
		return SettlePending, nil
	}
}

// applyDuePlanChange makes a pending change whose date has passed the
// current plan (sub and the company's plan_code), clearing the pending
// fields. sub.Plan is left for the caller to reload.
func applyDuePlanChange(db *gorm.DB, logger *zap.Logger, sub *company_models.Subscription, company *company_models.Company) error {
	if sub.NextPlanCode == "" || sub.PlanChangeAt == nil || sub.PlanChangeAt.After(now()) {
		return nil
	}
	newCode := sub.NextPlanCode
	sub.PlanCode = newCode
	sub.NextPlanCode = ""
	sub.PlanChangeAt = nil
	sub.NextPlanPaid = false
	sub.Plan = company_models.Plan{}
	if err := db.Model(company).Update("plan_code", newCode).Error; err != nil {
		return err
	}
	if err := db.Omit(clause.Associations).Save(sub).Error; err != nil {
		return err
	}
	logger.Info("Applied due deferred plan change before settling a payment",
		zap.Uint("subscription_id", sub.ID), zap.String("plan_code", newCode))
	return nil
}

// ApplyPaidSubscription applies a confirmed SubscriptionPayment to its Subscription.
// sub.Plan must be preloaded (its Price is used to decide whether a plan change should be
// deferred to period end or applied immediately).
// It is not idempotent on its own: go through SettlePayment, which claims the
// payment first.
func ApplyPaidSubscription(db *gorm.DB, logger *zap.Logger, sub *company_models.Subscription, company *company_models.Company, payment *company_models.SubscriptionPayment) error {
	isUpgrade := payment.Months == 0 && payment.TargetPlanCode != "" && payment.TargetPlanCode != sub.PlanCode

	if isUpgrade {
		// Upgrade proration paid — apply plan immediately, no period extension
		sub.PlanCode = payment.TargetPlanCode
		sub.Status = "active"
		sub.NextPlanCode = ""
		sub.PlanChangeAt = nil
		sub.NextPlanPaid = false
		if err := db.Model(company).Update("plan_code", payment.TargetPlanCode).Error; err != nil {
			return err
		}
		if err := db.Omit(clause.Associations).Save(sub).Error; err != nil {
			return err
		}
		logger.Info("Upgrade confirmed, plan applied immediately",
			zap.Uint("subscription_id", sub.ID),
			zap.String("plan_code", payment.TargetPlanCode))
		return nil
	}

	months := payment.Months
	if months <= 0 {
		months = 1
	}

	// Only defer the plan change to period end when the CURRENT plan is also paid
	// (e.g. downgrading a paid plan). Coming from a free/trial plan, the change
	// always applies immediately, regardless of remaining trial time.
	isActivePlanChange := payment.TargetPlanCode != "" &&
		payment.TargetPlanCode != sub.PlanCode &&
		sub.ExpiresAt.After(now()) &&
		sub.Plan.Price > 0

	pendingChange := sub.NextPlanCode != "" && sub.PlanChangeAt != nil && sub.PlanChangeAt.After(now())

	if isActivePlanChange {
		// Active paid subscription with plan change — defer features to the
		// end of the current plan's period; the months bought go after it.
		// With a change already pending, the current plan still ends at its
		// PlanChangeAt: a second renewal of the next plan only adds months
		// (it must not push the switch to the new expiry, which would give the
		// dearer plan for months paid at the cheaper price).
		planChangeAt := sub.ExpiresAt
		if pendingChange {
			planChangeAt = *sub.PlanChangeAt
			if sub.NextPlanPaid && sub.NextPlanCode != payment.TargetPlanCode {
				// Only reachable with an old checkout link (PaySubscription
				// refuses it): months already bought for NextPlanCode now run
				// on the new target. Flag it for the backoffice.
				logger.Warn("Paid deferred plan change replaced by another paid plan",
					zap.Uint("subscription_id", sub.ID),
					zap.String("previous_next_plan", sub.NextPlanCode),
					zap.String("new_next_plan", payment.TargetPlanCode),
					zap.Uint("payment_id", payment.ID))
			}
		}
		sub.ExpiresAt = company_models.AddMonths(sub.ExpiresAt, months)
		sub.NextPlanCode = payment.TargetPlanCode
		sub.PlanChangeAt = &planChangeAt
		sub.NextPlanPaid = true
	} else if pendingChange && sub.ExpiresAt.After(now()) &&
		(payment.TargetPlanCode == "" || payment.TargetPlanCode == sub.PlanCode) {
		// Renewal of the current plan while a change is pending.
		sub.ExpiresAt = company_models.AddMonths(sub.ExpiresAt, months)
		if sub.NextPlanPaid {
			// Months of the next plan were already bought and sit before these;
			// the model holds one switch, so the clinic stays on the next plan
			// for these months too. PaySubscription refuses this checkout; it
			// only happens with an old link. Flag it for the backoffice.
			logger.Warn("Current-plan renewal paid while a paid plan change is pending",
				zap.Uint("subscription_id", sub.ID),
				zap.String("next_plan", sub.NextPlanCode),
				zap.Uint("payment_id", payment.ID))
		} else {
			// Paying the current plan again means keeping it: drop the
			// requested (unpaid) downgrade.
			sub.NextPlanCode = ""
			sub.PlanChangeAt = nil
		}
	} else {
		// An expired subscription restarts today (to the end of the day, like any
		// expiry); the months it spent expired are not charged.
		start := sub.ExpiresAt
		if today := now().In(company_models.SubscriptionLocation); start.Before(today) {
			start = time.Date(today.Year(), today.Month(), today.Day(), 23, 59, 59, 0, company_models.SubscriptionLocation)
		}
		sub.ExpiresAt = company_models.AddMonths(start, months)
		if payment.TargetPlanCode != "" && payment.TargetPlanCode != sub.PlanCode {
			sub.PlanCode = payment.TargetPlanCode
			sub.NextPlanCode = ""
			sub.PlanChangeAt = nil
			sub.NextPlanPaid = false
			if err := db.Model(company).Update("plan_code", payment.TargetPlanCode).Error; err != nil {
				return err
			}
		}
	}

	sub.Status = "active"
	if err := db.Omit(clause.Associations).Save(sub).Error; err != nil {
		return err
	}
	logger.Info("Subscription renewed",
		zap.Uint("subscription_id", sub.ID),
		zap.Int("months", months),
		zap.Time("new_expires_at", sub.ExpiresAt),
		zap.Bool("plan_change_deferred", isActivePlanChange))
	return nil
}
