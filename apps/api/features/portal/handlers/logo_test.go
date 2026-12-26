package portal_handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	tenant_models "pengi-med-saas/features/tenants/models"

	"github.com/gin-gonic/gin"
)

// A stored logo is revalidated once its max-age passes: 304 while it is the
// same image, the new one after the clinic replaces it.
func TestGetLogo_RevalidatesByContent(t *testing.T) {
	f := newFixture(t)
	const png = "\x89PNG\x0D\x0A\x1A\x0A"
	path := "logo.png"
	if err := f.db.Model(&tenant_models.Tenant{}).Where("id = ?", f.own.ID).Update("logo_path", path).Error; err != nil {
		t.Fatal(err)
	}
	get := func(etag string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		_, r := gin.CreateTestContext(w)
		r.GET("/clinics/:slug/logo", f.auth.GetLogo)
		req := httptest.NewRequest(http.MethodGet, "/clinics/"+f.own.Slug+"/logo", nil)
		req.Header.Set("If-None-Match", etag)
		r.ServeHTTP(w, req)
		return w
	}
	write := func(data string) {
		t.Helper()
		if err := f.files.Write(f.own.ID, path, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}

	write(png + "one")
	first := get("")
	if first.Code != http.StatusOK || first.Body.String() != png+"one" || first.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("first load = %d %s %q", first.Code, first.Header().Get("Content-Type"), first.Body)
	}
	etag := first.Header().Get("ETag")
	if w := get(etag); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Fatalf("unchanged logo = %d with %d bytes, want an empty 304", w.Code, w.Body.Len())
	}
	write(png + "two")
	if w := get(etag); w.Code != http.StatusOK || w.Body.String() != png+"two" {
		t.Fatalf("replaced logo = %d %q, want the new image", w.Code, w.Body)
	}
}
