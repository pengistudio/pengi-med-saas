package clinical_handlers

import (
	"encoding/base64"
	"fmt"
	"html/template"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"pengi-med-saas/core/numwords"
	"pengi-med-saas/core/tenantfiles"
	clinical_templates "pengi-med-saas/features/clinical/templates"
	company_models "pengi-med-saas/features/companies/models"
	tenant_models "pengi-med-saas/features/tenants/models"
)

// defaultTradeName is printed when the clinic has no trade name.
const defaultTradeName = "Consultorio Médico"

// documentLetterhead is the clinic's data every clinical document prints at
// the top. db must be bound to tenantID.
func documentLetterhead(db *gorm.DB, files tenantfiles.Store, logger *zap.Logger, tenantID uint) (clinical_templates.Letterhead, error) {
	var company company_models.Company
	if err := db.Order("id").Limit(1).Find(&company).Error; err != nil {
		return clinical_templates.Letterhead{}, fmt.Errorf("letterhead: company: %w", err)
	}
	// tenants is the tenant table itself (no tenant_id column): by primary key.
	var tenant tenant_models.Tenant
	if err := db.Select("id", "address", "office_address", "city", "contact_phone", "contact_email", "logo_path").
		Where("id = ?", tenantID).Limit(1).Find(&tenant).Error; err != nil {
		return clinical_templates.Letterhead{}, fmt.Errorf("letterhead: tenant: %w", err)
	}

	tradeName := defaultTradeName
	if company.TradeName != "" {
		tradeName = company.TradeName
	}
	return clinical_templates.Letterhead{
		Logo:      logoDataURI(files, logger, tenantID, tenant.LogoPath),
		TradeName: tradeName,
		Address:   tenant.PrintedAddress(),
		City:      strings.TrimSpace(tenant.City),
		Phone:     strings.TrimSpace(tenant.ContactPhone),
		Email:     strings.TrimSpace(tenant.ContactEmail),
	}, nil
}

// logoDataURI embeds the tenant's logo as a data: URI. A logo that is missing
// or is not an image is logged and left out: it must not block a document.
func logoDataURI(files tenantfiles.Store, logger *zap.Logger, tenantID uint, logoPath *string) template.URL {
	if logoPath == nil || *logoPath == "" {
		return ""
	}
	// LogoPath is a disk path; the store only takes names inside the tenant's
	// own folder.
	data, err := files.Read(tenantID, filepath.Base(*logoPath))
	if err != nil {
		logger.Warn("letterhead without logo: cannot read it", zap.Uint("tenant_id", tenantID), zap.Error(err))
		return ""
	}
	contentType := http.DetectContentType(data)
	if contentType != "image/png" && contentType != "image/jpeg" { // what UploadLogo accepts
		logger.Warn("letterhead without logo: not a PNG or JPEG", zap.Uint("tenant_id", tenantID), zap.String("content_type", contentType))
		return ""
	}
	return template.URL("data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data))
}

// restText is a certificate's rest period in digits and words, as the IESS
// asks: "3 (tres) días, desde el 15/09/2026 (quince de …) hasta el …". It
// prints only what is stored, and "" without a rest period. from and to are
// date columns (midnight UTC): they are never converted to another zone,
// which would move them a day.
func restText(days *int, from, to *time.Time) string {
	var parts []string
	if from != nil {
		parts = append(parts, "desde el "+dateDigitsAndWords(*from))
	}
	if to != nil {
		parts = append(parts, "hasta el "+dateDigitsAndWords(*to))
	}
	period := strings.Join(parts, " ")

	if days == nil || *days <= 0 {
		if period == "" {
			return ""
		}
		return strings.ToUpper(period[:1]) + period[1:]
	}
	unit := "días"
	if *days == 1 {
		unit = "día"
	}
	text := fmt.Sprintf("%d (%s) %s", *days, numwords.BeforeNoun(*days), unit)
	if period != "" {
		text += ", " + period
	}
	return text
}

func dateDigitsAndWords(t time.Time) string {
	return t.Format("02/01/2006") + " (" + numwords.Date(t) + ")"
}
