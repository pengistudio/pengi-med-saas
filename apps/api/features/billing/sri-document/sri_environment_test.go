package sri_document

import (
	"errors"
	"strings"
	"testing"

	billing_models "pengi-med-saas/features/billing/models"
	tenant_models "pengi-med-saas/features/tenants/models"

	"gorm.io/gorm"
)

// A document is signed, sent and queried in its own ambiente, whatever the
// tenant's current one (docs/adr/0006-ambiente-sri-por-tenant.md).
func TestProcess_UsesTheDocumentsEnvironmentNotTheTenants(t *testing.T) {
	for _, tc := range []struct {
		name            string
		tenantEnv, doc  string
		wantCode        string
		wantKeyAmbiente byte
	}{
		{"test document of a tenant now in producción", "prod", "test", "1", '1'},
		{"producción document of a tenant back in pruebas", "test", "prod", "2", '2'},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if err := f.db.Model(&f.tenant).Update("sri_environment", tc.tenantEnv).Error; err != nil {
				t.Fatal(err)
			}
			var built []string
			f.kind.BuildXML = func(db *gorm.DB, id uint, tenant tenant_models.Tenant, accessKey string, sriEnv string) (string, error) {
				built = append(built, sriEnv)
				return "<factura>" + accessKey + "</factura>", nil
			}
			inv := f.invoice(billing_models.InvoiceStatusPending)
			if err := f.db.Model(&inv).Update("sri_environment", tc.doc).Error; err != nil {
				t.Fatal(err)
			}

			if err := f.process(inv.ID); err != nil {
				t.Fatalf("process: %v", err)
			}

			got := f.reload(inv.ID)
			if got.Status != billing_models.InvoiceStatusAuthorized || got.AccessKey == nil {
				t.Fatalf("status %s, key %v", got.Status, got.AccessKey)
			}
			if (*got.AccessKey)[23] != tc.wantKeyAmbiente {
				t.Errorf("access key %s: digit 24 = %c, want %c", *got.AccessKey, (*got.AccessKey)[23], tc.wantKeyAmbiente)
			}
			for what, envs := range map[string][]string{"BuildXML": built, "reception": f.gateway.receptionEnvs, "authorization": f.gateway.authEnvs} {
				if len(envs) != 1 || envs[0] != tc.wantCode {
					t.Errorf("%s ambientes = %v, want [%s]", what, envs, tc.wantCode)
				}
			}
		})
	}
}

// A document received in one ambiente keeps being queried there after the
// tenant moves: its key says where the SRI holds it.
func TestProcess_ReceivedDocumentIsQueriedInItsKeysAmbiente(t *testing.T) {
	f := newFixture(t)
	if err := f.db.Model(&f.tenant).Update("sri_environment", "prod").Error; err != nil {
		t.Fatal(err)
	}
	inv := f.invoice(billing_models.InvoiceStatusValidated)
	// Even a row whose sri_environment disagrees: the key digit 24 rules.
	key := strings.Repeat("0", 23) + "1" + strings.Repeat("0", 25)
	if err := f.db.Model(&inv).Updates(map[string]any{"access_key": key, "sri_environment": "prod"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.process(inv.ID); err != nil {
		t.Fatalf("process: %v", err)
	}
	if len(f.gateway.authEnvs) != 1 || f.gateway.authEnvs[0] != "1" {
		t.Fatalf("queried ambientes %v, want [1]", f.gateway.authEnvs)
	}
}

// Test-ambiente documents are never emailed: not automatically on
// authorization, not on request.
func TestEmail_TestEnvironmentDocumentsAreNotEmailed(t *testing.T) {
	f, m := newEmailFixture(t)
	inv := f.emailInvoice(ptr("ana@example.com"))
	if err := f.db.Model(&inv).Update("sri_environment", tenant_models.SriEnvironmentTest).Error; err != nil {
		t.Fatal(err)
	}

	if err := f.process(inv.ID); err != nil {
		t.Fatalf("process: %v", err)
	}
	got := f.reload(inv.ID)
	if got.Status != billing_models.InvoiceStatusAuthorized {
		t.Fatalf("status = %s, want authorized", got.Status)
	}
	if len(m.sent) != 0 || got.EmailedAt != nil || got.EmailError != nil {
		t.Fatalf("sent %d, emailed_at %v, email_error %v: a test document must not be emailed", len(m.sent), got.EmailedAt, got.EmailError)
	}

	if _, err := f.docs.SendEmail(f.kind, f.tenant.ID, inv.ID, "ana@example.com"); !errors.Is(err, ErrTestEnvironment) {
		t.Fatalf("SendEmail err = %v, want ErrTestEnvironment", err)
	}
	if len(m.sent) != 0 {
		t.Fatalf("sent %d emails on request, want 0", len(m.sent))
	}
}
