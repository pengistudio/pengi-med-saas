package company_models

import (
	"time"

	"gorm.io/gorm"
)

// PaymentStatusReview marks a payment the gateway reports as paid but that was
// not applied automatically (amount/currency/order mismatch, or an upgrade
// priced against a subscription that has changed since). The money is
// recorded; someone in the backoffice must apply or refund it. ReviewReason
// says why.
const PaymentStatusReview = "review"

type SubscriptionPayment struct {
	gorm.Model
	CompanyID       uint         `json:"company_id"`
	SubscriptionID  uint         `json:"subscription_id"`
	Subscription    Subscription `gorm:"foreignKey:SubscriptionID" json:"subscription"`
	DlocalPaymentID string       `json:"dlocal_payment_id"`
	OrderID         string       `gorm:"uniqueIndex" json:"order_id"`
	Amount          float64      `json:"amount"`
	Currency        string       `json:"currency"`
	Status          string       `json:"status"`
	CheckoutURL     string       `json:"checkout_url"`
	TargetPlanCode  string       `json:"target_plan_code"`
	// Months the payment buys; 0 = upgrade proration (no period extension).
	// No gorm default: with `default:1` GORM skipped the zero on insert and
	// every proration was stored as a 1-month renewal.
	Months int `json:"months"`
	// For an upgrade proration (Months == 0): the plan and expiry the amount
	// was computed from. If the subscription no longer matches when it is
	// paid, the proration is stale and goes to review instead of applying.
	BasisPlanCode  string     `json:"basis_plan_code"`
	BasisExpiresAt *time.Time `json:"basis_expires_at"`
	ReviewReason   string     `json:"review_reason"`
}
