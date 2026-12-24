package tenant_dto

import "strings"

// UpdateContactDTO replaces the clinic's contact data. Every field must be
// sent, so a client that forgets one does not erase it; "" clears it.
type UpdateContactDTO struct {
	OfficeAddress *string `json:"office_address" binding:"required"`
	City          *string `json:"city" binding:"required"`
	ContactPhone  *string `json:"contact_phone" binding:"required"`
	ContactEmail  *string `json:"contact_email" binding:"required"`
}

// Trim removes the surrounding spaces of every field.
func (d *UpdateContactDTO) Trim() {
	for _, f := range []*string{d.OfficeAddress, d.City, d.ContactPhone, d.ContactEmail} {
		*f = strings.TrimSpace(*f)
	}
}

// ContactDTO is the clinic's contact data as printed on clinical documents.
type ContactDTO struct {
	OfficeAddress string `json:"office_address"`
	City          string `json:"city"`
	ContactPhone  string `json:"contact_phone"`
	ContactEmail  string `json:"contact_email"`
	// RegisteredAddress is the SRI dirección matriz, printed while
	// OfficeAddress is empty. Read-only here (PUT /tenants/sri/info).
	RegisteredAddress string `json:"registered_address"`
}
