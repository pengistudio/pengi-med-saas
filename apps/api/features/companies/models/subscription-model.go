package company_models

import (
	"time"

	"gorm.io/gorm"
)

type Subscription struct {
	gorm.Model
	Status       string     `gorm:"not null" json:"status"`
	PlanCode     string     `gorm:"not null" json:"plan_code"`
	Plan         Plan       `gorm:"foreignKey:PlanCode;references:Code" json:"plan"`
	ExpiresAt    time.Time  `gorm:"not null" json:"expires_at"`
	NextPlanCode string     `gorm:"default:''" json:"next_plan_code"`
	PlanChangeAt *time.Time `json:"plan_change_at"`
	// NextPlanPaid: the pending change was bought (months of NextPlanCode
	// paid and added to ExpiresAt), not just requested. A paid change can't
	// be cancelled, or the clinic would keep the dearer plan for months paid
	// at the cheaper price.
	NextPlanPaid bool    `gorm:"not null;default:false" json:"next_plan_paid"`
	CompanyID    uint    `gorm:"index:idx_subscriptions_company_id"`
	Company      Company `gorm:"foreignKey:CompanyID" json:"company"`
}

func (s *Subscription) Save(db *gorm.DB) error {
	return db.Save(s).Error
}
