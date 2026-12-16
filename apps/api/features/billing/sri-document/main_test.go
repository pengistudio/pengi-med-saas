package sri_document

import (
	"os"
	"testing"
)

// TestMain clears SRI_PROVIDER_RUC: the API container gets the root .env, and
// a provider RUC set there would add a "RUC Proveedor" field to every XML and
// RIDE these tests compare. Tests that need it set it with t.Setenv.
func TestMain(m *testing.M) {
	_ = os.Unsetenv("SRI_PROVIDER_RUC")
	os.Exit(m.Run())
}
