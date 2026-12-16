package y2026

import (
	"fmt"
	"testing"

	"pengi-med-saas/core/database"
	"pengi-med-saas/core/tenantdb"
	tenant_models "pengi-med-saas/features/tenants/models"
	"pengi-med-saas/testutils"
)

func TestNormalizeTenantSriLegends(t *testing.T) {
	db := testutils.SetupTestDB(t, &tenant_models.Tenant{})
	sys := tenantdb.System(db)
	ptr := testutils.Ptr[string]
	const e, p = tenant_models.RimpeEntrepreneurLegend, tenant_models.RimpePopularBusinessLegend

	cases := []struct {
		name                 string
		micro, agent, rimpe  *string
		wantAgent, wantRimpe *string
		deleted              bool
	}{
		{"nothing set", nil, nil, nil, nil, nil, false},
		{"already canonical", nil, ptr("12345678"), ptr(e), ptr("12345678"), ptr(e), false},
		{"microempresas SI, leading zeros, lowercase rimpe", ptr("SI"), ptr("00000001"), ptr("contribuyente régimen rimpe"), ptr("1"), ptr(e), false},
		{"negocio popular short form", nil, ptr(" 42 "), ptr("Negocio Popular"), ptr("42"), ptr(p), false},
		{"unrecognized values", ptr("NO"), ptr("NAC-DNCRASC20-00000001"), ptr("SI"), nil, nil, false},
		{"too long and all zeros", nil, ptr("123456789"), ptr("régimen general"), nil, nil, false},
		{"empty strings", ptr(""), ptr(""), ptr("  "), nil, nil, false},
		{"all zeros agent", nil, ptr("0000"), ptr(p), nil, ptr(p), false},
		{"soft-deleted tenant", ptr("SI"), ptr("007"), ptr("rimpe"), ptr("7"), ptr(e), true},
	}
	ids := make([]uint, len(cases))
	for i, tc := range cases {
		tenant := tenant_models.Tenant{
			Name: tc.name, Slug: fmt.Sprintf("sri-legends-%d", i), DisplayToken: fmt.Sprintf("tok-sri-legends-%d", i),
			MicroenterpriseRegime: tc.micro, WithholdingAgent: tc.agent, RimpeTaxpayer: tc.rimpe,
		}
		if err := sys.Create(&tenant).Error; err != nil {
			t.Fatal(err)
		}
		if tc.deleted {
			if err := sys.Delete(&tenant).Error; err != nil {
				t.Fatal(err)
			}
		}
		ids[i] = tenant.ID
	}

	m, ok := database.GlobalDBMap["DB20261215_1"]
	if !ok {
		t.Fatal("migration DB20261215_1 not registered")
	}
	// Twice: the second run must find nothing to change and keep the result.
	for run := 1; run <= 2; run++ {
		if err := m.Execute(db); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		for i, tc := range cases {
			var got tenant_models.Tenant
			if err := sys.Unscoped().First(&got, ids[i]).Error; err != nil {
				t.Fatal(err)
			}
			if got.MicroenterpriseRegime != nil {
				t.Errorf("run %d, %s: microenterprise_regime = %q, want NULL", run, tc.name, *got.MicroenterpriseRegime)
			}
			if legendOrNull(got.WithholdingAgent) != legendOrNull(tc.wantAgent) {
				t.Errorf("run %d, %s: withholding_agent = %s, want %s", run, tc.name, legendOrNull(got.WithholdingAgent), legendOrNull(tc.wantAgent))
			}
			if legendOrNull(got.RimpeTaxpayer) != legendOrNull(tc.wantRimpe) {
				t.Errorf("run %d, %s: rimpe_taxpayer = %s, want %s", run, tc.name, legendOrNull(got.RimpeTaxpayer), legendOrNull(tc.wantRimpe))
			}
		}
	}
}

func legendOrNull(s *string) string {
	if s == nil {
		return "NULL"
	}
	return fmt.Sprintf("%q", *s)
}
