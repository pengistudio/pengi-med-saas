package clinical_handlers

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
	"gorm.io/datatypes"

	"pengi-med-saas/core/pdfrender"
	clinical_models "pengi-med-saas/features/clinical/models"
	doctor_models "pengi-med-saas/features/doctors/models"
	signature_services "pengi-med-saas/features/signatures/services"
)

func TestPrescriptionIndications(t *testing.T) {
	items := []clinical_models.PrescriptionItem{
		{Medication: "Amoxicilina 500 mg", Dose: "1 cápsula", Frequency: "cada 8 horas", Duration: "7 días"},
		{Medication: "Suero oral"},
	}
	const content = "Amoxicilina 500 mg\nSuero oral"
	cases := map[string]struct {
		rx   clinical_models.Prescription
		want string
	}{
		"legacy structured gets the names": {
			clinical_models.Prescription{Content: content, Indications: "1 cápsula — cada 8 horas — 7 días\n", Items: items},
			"Amoxicilina 500 mg: 1 cápsula — cada 8 horas — 7 días\nSuero oral",
		},
		"edited text wins over stale items": {
			clinical_models.Prescription{Content: content, Indications: "1 cápsula — cada 12 horas", Items: items},
			"1 cápsula — cada 12 horas",
		},
		"edited medication wins over stale items": {
			clinical_models.Prescription{Content: "Cefalexina 500 mg\nSuero oral", Indications: "1 cápsula — cada 8 horas — 7 días\n", Items: items},
			"1 cápsula — cada 8 horas — 7 días\n",
		},
		"free text is untouched": {
			clinical_models.Prescription{Content: "Paracetamol", Indications: "Reposo"},
			"Reposo",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := prescriptionIndications(&tc.rx); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDownloadPrescription_PrintsOfficeDataAndRecordDiagnosis(t *testing.T) {
	f := newSigningFixture(t)
	h := NewDownloadRecordHandler(f.db, zap.NewNop(), pdfrender.New(f.files, f.conv), signature_services.NewSigner(f.db, f.files), f.files)

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(f.db.Model(&f.tenant).Update("address", "Av. Quito 123").Error)
	must(f.db.Model(&f.patient).Updates(map[string]any{"phone": "0911111111", "diagnosis": "Diagnóstico antiguo"}).Error)
	doctor := doctor_models.Doctor{TenantID: f.tenant.ID, FullName: "Dra. Uno", Specialty: "cardiology", Phone: "0922222222", Active: true}
	must(f.db.Create(&doctor).Error)
	rx := clinical_models.Prescription{Content: "Amoxicilina", Indications: "1 cápsula", DoctorID: &doctor.ID,
		Items: []clinical_models.PrescriptionItem{{Medication: "Amoxicilina", Dose: "1 cápsula"}}}
	must(f.db.Create(&rx).Error)
	soap := clinical_models.SOAPRecord{}
	must(f.db.Create(&soap).Error)
	record := clinical_models.MedicalRecord{TenantID: f.tenant.ID, PatientID: f.patient.ID, Date: time.Now(), SOAPRecordID: soap.ID,
		PrescriptionID: &rx.ID, DoctorID: &doctor.ID, Diagnoses: datatypes.JSON(`[{"code":"J02.9","title":"Faringitis aguda"}]`)}
	must(f.db.Create(&record).Error)

	render := func() string {
		t.Helper()
		c, w := f.ctx(record.ID, nil)
		h.DownloadPrescription(c)
		if w.Code != http.StatusOK {
			t.Fatalf("status %d: %s", w.Code, w.Body.String())
		}
		return f.conv.html
	}

	html := render()
	for _, want := range []string{"Av. Quito 123", "Teléfono:</span> 0922222222", "J02.9 Faringitis aguda", "Amoxicilina: 1 cápsula"} {
		if !strings.Contains(html, want) {
			t.Errorf("prescription missing %q", want)
		}
	}
	for _, bad := range []string{"Teléfono:</span> 0911111111", "Diagnóstico antiguo"} {
		if strings.Contains(html, bad) {
			t.Errorf("prescription prints %q", bad)
		}
	}

	// Without diagnoses, address or doctor phone: patient's diagnosis, no empty labels.
	must(f.db.Model(&record).Update("diagnoses", datatypes.JSON(`[]`)).Error)
	must(f.db.Model(&f.tenant).Update("address", "").Error)
	must(f.db.Model(&doctor).Update("phone", "").Error)
	html = render()
	if !strings.Contains(html, "Diagnóstico antiguo") {
		t.Error("patient's diagnosis should be the fallback")
	}
	if strings.Contains(html, "Dirección:") || strings.Contains(html, "Teléfono:</span>") {
		t.Error("empty office data should be hidden")
	}
}
