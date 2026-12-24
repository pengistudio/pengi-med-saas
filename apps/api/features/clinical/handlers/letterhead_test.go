package clinical_handlers

import (
	"encoding/base64"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"pengi-med-saas/core/pdfrender"
	"pengi-med-saas/core/tenantdb"
	clinical_models "pengi-med-saas/features/clinical/models"
	clinical_templates "pengi-med-saas/features/clinical/templates"
	company_models "pengi-med-saas/features/companies/models"
	doctor_data "pengi-med-saas/features/doctors/data"
	doctor_models "pengi-med-saas/features/doctors/models"
	signature_services "pengi-med-saas/features/signatures/services"
	tenant_models "pengi-med-saas/features/tenants/models"
	user_models "pengi-med-saas/features/users/models"
)

func TestRestText(t *testing.T) {
	day := func(d int) *time.Time {
		v := time.Date(2026, 9, d, 0, 0, 0, 0, time.UTC)
		return &v
	}
	n := func(v int) *int { return &v }
	const from, to = "15/09/2026 (quince de septiembre de dos mil veintiséis)", "17/09/2026 (diecisiete de septiembre de dos mil veintiséis)"
	cases := map[string]struct {
		days     *int
		from, to *time.Time
		want     string
	}{
		"days and dates":     {n(3), day(15), day(17), "3 (tres) días, desde el " + from + " hasta el " + to},
		"one day":            {n(1), day(15), day(15), "1 (un) día, desde el " + from + " hasta el " + from},
		"only days":          {n(21), nil, nil, "21 (veintiún) días"},
		"only dates":         {nil, day(15), day(17), "Desde el " + from + " hasta el " + to},
		"days and start":     {n(3), day(15), nil, "3 (tres) días, desde el " + from},
		"only end":           {nil, nil, day(17), "Hasta el " + to},
		"nothing":            {nil, nil, nil, ""},
		"zero days is unset": {n(0), nil, nil, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := restText(tc.days, tc.from, tc.to); got != tc.want {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestSpecialtyText(t *testing.T) {
	for name, tc := range map[string]struct {
		doctor doctor_models.Doctor
		want   string
	}{
		"catalog":             {doctor_models.Doctor{Specialty: "cardiology"}, "Cardiología"},
		"other":               {doctor_models.Doctor{Specialty: "other", SpecialtyOther: " Medicina estética "}, "Medicina estética"},
		"other without name":  {doctor_models.Doctor{Specialty: "other"}, ""},
		"stale other name":    {doctor_models.Doctor{Specialty: "cardiology", SpecialtyOther: "Otra"}, "Cardiología"},
		"unknown code":        {doctor_models.Doctor{Specialty: "alchemy"}, ""},
		"none":                {doctor_models.Doctor{}, ""},
		"unreviewed default":  {doctor_models.Doctor{Specialty: doctor_data.DefaultSpecialty, NeedsReview: true}, ""},
		"reviewed default":    {doctor_models.Doctor{Specialty: doctor_data.DefaultSpecialty}, "Medicina general"},
		"unreviewed but real": {doctor_models.Doctor{Specialty: "cardiology", NeedsReview: true}, "Cardiología"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := specialtyText(&tc.doctor); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
	for _, code := range doctor_data.Specialties {
		if code == doctor_data.SpecialtyOther {
			continue
		}
		if got := specialtyText(&doctor_models.Doctor{Specialty: code}); got == "" || strings.HasPrefix(got, "doctors.") {
			t.Errorf("%s has no Spanish label: %q", code, got)
		}
	}
}

func TestLetterhead_AddressLine(t *testing.T) {
	for _, tc := range []struct{ address, city, want string }{
		{"Av. Quito 123", "Guayaquil", "Av. Quito 123, Guayaquil"},
		{"Av. Quito 123", "Quito", "Av. Quito 123, Quito"},
		{"Av. Amazonas 1, QUITO.", "Quito", "Av. Amazonas 1, QUITO."},
		{"Av. Amazonas 1, Quito", "Quito", "Av. Amazonas 1, Quito"},
		{"Av. Amazonas 1 (Quito", "Quito", "Av. Amazonas 1 (Quito"},
		{"Quito", "Quito", "Quito"},
		{"Av. Iñaquito", "Quito", "Av. Iñaquito, Quito"},
		{"Calle Portoviejo", "Viejo", "Calle Portoviejo, Viejo"},
		{"Av. Amazonas 1", "", "Av. Amazonas 1"},
		{"", "Quito", "Quito"},
		{"", "", ""},
	} {
		if got := (clinical_templates.Letterhead{Address: tc.address, City: tc.city}).AddressLine(); got != tc.want {
			t.Errorf("AddressLine(%q, %q) = %q, want %q", tc.address, tc.city, got, tc.want)
		}
	}
}

// letterheadFixture renders the four clinical documents of the fixture's
// clinic, with another clinic beside it that has all its data set.
type letterheadFixture struct {
	*signingFixture
	other  tenant_models.Tenant
	doctor doctor_models.Doctor
	render map[string]func() string
}

const (
	ownLogo   = "\x89PNG\r\n\x1a\nOWN-LOGO"
	otherLogo = "\x89PNG\r\n\x1a\nOTHER-LOGO"
)

func newLetterheadFixture(t *testing.T) *letterheadFixture {
	t.Helper()
	base := newSigningFixture(t)
	f := &letterheadFixture{signingFixture: base}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(f.db.AutoMigrate(&clinical_models.ExamOrder{}, &clinical_models.ExamOrderItem{}, &clinical_models.PatientAttachment{}, &user_models.User{}))

	now := time.Now().UnixNano()
	f.other = tenant_models.Tenant{Name: "Other", Slug: fmt.Sprintf("lh-%d", now), DisplayToken: fmt.Sprintf("tok-lh-%d", now),
		OfficeAddress: "Dirección ajena", City: "Ciudad ajena", ContactPhone: "0900000000", ContactEmail: "ajeno@otra.ec"}
	must(f.db.Create(&f.other).Error)
	must(f.db.Create(&company_models.Company{TenantID: f.other.ID, LegalName: "Otra", TradeName: "Clínica Ajena", PlanCode: "P"}).Error)
	must(f.db.Create(&company_models.Company{TenantID: f.tenant.ID, LegalName: "Propia", TradeName: "Clínica Propia", PlanCode: "P"}).Error)
	f.setLogo(f.other.ID, "logo.png", otherLogo)

	f.doctor = doctor_models.Doctor{TenantID: f.tenant.ID, FullName: "Dra. Uno", Specialty: "cardiology", IDNumber: "0102030405", ProfessionalRegistry: "REG-1", Active: true}
	must(f.db.Create(&f.doctor).Error)

	report := clinical_models.MedicalReport{TenantID: f.tenant.ID, PatientID: f.patient.ID, DoctorID: &f.doctor.ID}
	must(f.db.Create(&report).Error)
	// The dates as the web sends them: Ecuador's midnight, in UTC.
	days, from, to := 3, time.Date(2026, 9, 15, 5, 0, 0, 0, time.UTC), time.Date(2026, 9, 17, 5, 0, 0, 0, time.UTC)
	certificate := clinical_models.MedicalCertificate{TenantID: f.tenant.ID, PatientID: f.patient.ID, DoctorID: &f.doctor.ID, RestDays: &days, RestFrom: &from, RestTo: &to}
	must(f.db.Create(&certificate).Error)
	rx := clinical_models.Prescription{Content: "Amoxicilina", Indications: "1 cápsula", DoctorID: &f.doctor.ID}
	must(f.db.Create(&rx).Error)
	soap := clinical_models.SOAPRecord{}
	must(f.db.Create(&soap).Error)
	record := clinical_models.MedicalRecord{TenantID: f.tenant.ID, PatientID: f.patient.ID, Date: time.Now(), SOAPRecordID: soap.ID, PrescriptionID: &rx.ID, DoctorID: &f.doctor.ID}
	must(f.db.Create(&record).Error)
	order := clinical_models.ExamOrder{TenantID: f.tenant.ID, PatientID: f.patient.ID, DoctorID: &f.doctor.ID, Number: 1}
	must(f.db.Create(&order).Error)

	renderer := pdfrender.New(f.files, f.conv)
	signer := signature_services.NewSigner(f.db, f.files)
	prescriptions := NewDownloadRecordHandler(f.db, zap.NewNop(), renderer, signer, f.files)
	orders := NewExamOrderHandler(f.db, zap.NewNop(), nil, renderer, signer, f.files, f.files)
	download := func(id uint, handler func(*gin.Context)) func() string {
		return func() string {
			t.Helper()
			c, w := f.ctx(id, nil)
			handler(c)
			if w.Code != http.StatusOK {
				t.Fatalf("download = %d: %s", w.Code, w.Body.String())
			}
			return html.UnescapeString(f.conv.html)
		}
	}
	f.render = map[string]func() string{
		"report":       download(report.ID, f.docs.DownloadMedicalReport),
		"certificate":  download(certificate.ID, f.docs.DownloadMedicalCertificate),
		"prescription": download(record.ID, prescriptions.DownloadPrescription),
		"exam order":   download(order.ID, orders.DownloadExamOrder),
	}
	return f
}

func (f *letterheadFixture) setLogo(tenantID uint, name, content string) {
	f.t.Helper()
	if content != "" {
		if err := f.files.Write(tenantID, name, []byte(content)); err != nil {
			f.t.Fatal(err)
		}
	}
	// A disk path, as UploadLogo stores it.
	f.update(tenantID, map[string]any{"logo_path": fmt.Sprintf("storage/tenants/%d/%s", tenantID, name)})
}

func (f *letterheadFixture) update(tenantID uint, values map[string]any) {
	f.t.Helper()
	if err := f.db.Model(&tenant_models.Tenant{}).Where("id = ?", tenantID).Updates(values).Error; err != nil {
		f.t.Fatal(err)
	}
}

func (f *letterheadFixture) check(t *testing.T, want, bad []string) {
	t.Helper()
	for name, render := range f.render {
		out := render()
		for _, s := range want {
			if !strings.Contains(out, s) {
				t.Errorf("%s: missing %q", name, s)
			}
		}
		for _, s := range bad {
			if strings.Contains(out, s) {
				t.Errorf("%s: prints %q", name, s)
			}
		}
	}
}

func dataURI(content string) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte(content))
}

const logoTag = `<img class="letterhead-logo"`

func TestClinicalDocuments_PrintOwnLetterheadOnly(t *testing.T) {
	f := newLetterheadFixture(t)
	f.update(f.tenant.ID, map[string]any{"address": "Matriz 1", "office_address": "Consultorio 2", "city": "Guayaquil", "contact_phone": "042222222", "contact_email": "hola@propia.ec"})
	f.setLogo(f.tenant.ID, "logo.png", ownLogo)

	f.check(t,
		[]string{dataURI(ownLogo), "Clínica Propia", "Consultorio 2, Guayaquil", "Tel.: 042222222 · hola@propia.ec",
			"Dra. Uno", "Cardiología", "Cédula: 0102030405 · Reg. prof.: REG-1"},
		[]string{dataURI(otherLogo), "Clínica Ajena", "ajena", "0900000000", "ajeno@otra.ec", "Matriz 1", "ZgotmplZ"})

	certificate := f.render["certificate"]()
	for _, want := range []string{
		"Lugar y fecha de emisión:", "Guayaquil, " + time.Now().Format("02/01/2006"),
		"Historia clínica:</span>" + f.patient.Document,
		"3 (tres) días, desde el 15/09/2026 (quince de septiembre de dos mil veintiséis) hasta el 17/09/2026 (diecisiete de septiembre de dos mil veintiséis)",
	} {
		if !strings.Contains(certificate, want) {
			t.Errorf("certificate missing %q", want)
		}
	}
	if n := strings.Count(f.render["prescription"](), "Consultorio 2"); n != 2 { // once per half
		t.Errorf("the prescription prints the address %d times, want 2", n)
	}
}

// The other clinic was created after the fixture's own, so a tenant lookup
// that is not by ID would return the wrong one here.
func TestDocumentLetterhead_ReadsTheGivenTenant(t *testing.T) {
	f := newLetterheadFixture(t)
	f.update(f.tenant.ID, map[string]any{"address": "Matriz 1", "office_address": "Consultorio 2", "city": "Guayaquil", "contact_phone": "042222222", "contact_email": "hola@propia.ec"})
	f.setLogo(f.tenant.ID, "logo.png", ownLogo)

	for name, tc := range map[string]struct {
		tenantID uint
		want     clinical_templates.Letterhead
	}{
		"other": {f.other.ID, clinical_templates.Letterhead{Logo: template.URL(dataURI(otherLogo)), TradeName: "Clínica Ajena",
			Address: "Dirección ajena", City: "Ciudad ajena", Phone: "0900000000", Email: "ajeno@otra.ec"}},
		"own": {f.tenant.ID, clinical_templates.Letterhead{Logo: template.URL(dataURI(ownLogo)), TradeName: "Clínica Propia",
			Address: "Consultorio 2", City: "Guayaquil", Phone: "042222222", Email: "hola@propia.ec"}},
	} {
		got, err := documentLetterhead(tenantdb.ForTenant(f.db, tc.tenantID), f.files, zap.NewNop(), tc.tenantID)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got != tc.want {
			t.Errorf("%s: got %+v\nwant %+v", name, got, tc.want)
		}
	}
}

// A clinic with nothing set prints nothing extra, and never the other's data.
func TestClinicalDocuments_EmptyLetterheadIsHidden(t *testing.T) {
	f := newLetterheadFixture(t)
	if err := f.db.Model(&f.doctor).Updates(map[string]any{"specialty": "other", "specialty_other": "", "id_number": "", "professional_registry": ""}).Error; err != nil {
		t.Fatal(err)
	}
	f.check(t, []string{"Clínica Propia"},
		[]string{logoTag, otherLogo, "ajena", "Tel.:", `<div class="letterhead-line">`, `<div class="signature-detail">`, "Reg. prof.:", "Lugar y fecha"})
}

func TestClinicalDocuments_AddressFallsBackToRegistered(t *testing.T) {
	f := newLetterheadFixture(t)
	f.update(f.tenant.ID, map[string]any{"address": "Matriz 1"})
	f.check(t, []string{"Matriz 1"}, []string{"Dirección ajena"})
}

// A logo that can't be read, or isn't an image, is left out; the PDF is made.
func TestClinicalDocuments_BrokenLogoIsOmitted(t *testing.T) {
	f := newLetterheadFixture(t)
	f.setLogo(f.tenant.ID, "logo.png", "") // recorded, but the file is gone
	f.check(t, []string{"Clínica Propia"}, []string{logoTag})
	f.setLogo(f.tenant.ID, "logo.png", "<html>not an image</html>")
	f.check(t, []string{"Clínica Propia"}, []string{logoTag})
	// Even a path into the other clinic's folder only reads from its own.
	f.update(f.tenant.ID, map[string]any{"logo_path": fmt.Sprintf("storage/tenants/%d/logo.png", f.other.ID)})
	f.check(t, []string{"Clínica Propia"}, []string{logoTag, dataURI(otherLogo)})
}

// Templates clinics uploaded before the letterhead existed keep rendering.
func TestClinicalDocuments_OldCustomTemplateStillWorks(t *testing.T) {
	f := newLetterheadFixture(t)
	f.update(f.tenant.ID, map[string]any{"address": "Matriz 1"})
	src := `<p>{{.TradeName}}|{{.Address}}|{{.DoctorName}}|{{.DoctorRegistry}}|{{.DoctorPhone}}</p>{{if .Signature}}<img src="{{.Signature.QR}}">{{.Signature.Name}}{{end}}`
	if err := pdfrender.New(f.files, f.conv).Save(f.tenant.ID, clinical_templates.Prescription, []byte(src)); err != nil {
		t.Fatalf("old template rejected: %v", err)
	}
	if got := f.render["prescription"](); got != "<p>Clínica Propia|Matriz 1|Dra. Uno|REG-1|</p>" {
		t.Fatalf("got %q", got)
	}
}

// A long prescription continues on another sheet. The signature used to be
// pinned to the bottom of a fixed-height page and covered the medications.
func TestPrescriptionTemplate_LongTextIsNotCovered(t *testing.T) {
	src, err := clinical_templates.Prescription.DefaultSource()
	if err != nil {
		t.Fatal(err)
	}
	html := string(src)
	for _, pinned := range []string{"position: absolute", "position: fixed"} {
		if strings.Contains(html, pinned) {
			t.Errorf("%q takes a block out of the flow: it can cover the medications", pinned)
		}
	}
	if strings.Contains(html, ";\n            height: 148mm") {
		t.Error("a fixed page height makes long text overflow")
	}
	// Every sheet says whose prescription it is and how many there are.
	for _, want := range []string{"<tfoot>", `counter(page) " de " counter(pages)`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
}
