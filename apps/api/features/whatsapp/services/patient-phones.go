package whatsapp_services

import (
	"time"

	clinical_models "pengi-med-saas/features/clinical/models"

	"gorm.io/gorm"
)

// patientPhonesMaxAge is how long PatientPhones trusts what it read, so a long
// import still sees patients added or edited meanwhile.
const patientPhonesMaxAge = 2 * time.Second

// PatientPhones gives the same answer as MatchPatientByPhone for many phones,
// reading the tenant's patients on the first Match and again only once that
// read is older than patientPhonesMaxAge. It is meant for one import: not safe
// for concurrent use, not to be kept.
type PatientPhones struct {
	db     *gorm.DB
	ids    map[string]uint // normalized phone → patient; 0 when several share it
	readAt time.Time
	now    func() time.Time
}

// NewPatientPhones takes a handle bound to the tenant. It reads nothing yet.
func NewPatientPhones(db *gorm.DB) *PatientPhones {
	return &PatientPhones{db: db, now: time.Now}
}

// Match returns the id of the only patient whose phone normalizes to phone, or
// nil when there are none or several.
func (p *PatientPhones) Match(phone string) (*uint, error) {
	if p.ids == nil || p.now().Sub(p.readAt) > patientPhonesMaxAge {
		if err := p.read(); err != nil {
			return nil, err
		}
	}
	id := p.ids[phone]
	if id == 0 {
		return nil, nil
	}
	return &id, nil
}

func (p *PatientPhones) read() error {
	p.ids = nil // a failed read is retried by the next Match
	// Only the two columns: a full Patient per row is many times the memory.
	var rows []struct {
		ID    uint
		Phone string
	}
	if err := p.db.Model(&clinical_models.Patient{}).Select("id", "phone").Where("phone <> ''").Find(&rows).Error; err != nil {
		return err
	}
	ids := make(map[string]uint, len(rows))
	for _, r := range rows {
		n, err := NormalizePhone(r.Phone)
		if err != nil {
			continue
		}
		if _, shared := ids[n]; shared {
			ids[n] = 0
		} else {
			ids[n] = r.ID
		}
	}
	p.ids, p.readAt = ids, p.now()
	return nil
}
