package tenant_handlers

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"pengi-med-saas/core/envelope"
	tenant_models "pengi-med-saas/features/tenants/models"

	"github.com/gin-gonic/gin"
)

// The browser revalidates its stored logo on every page load. The URL is the
// same for every clinic and every version of the logo, so a 304 may only
// answer the exact image that clinic has now.
func TestDownloadLogo_RevalidatesByContent(t *testing.T) {
	h, own := newSettingsHandler(t)
	other := tenant_models.Tenant{Name: "Other", Slug: own.Slug + "-b", DisplayToken: own.DisplayToken + "-b"}
	if err := h.db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	const png = "\x89PNG\x0D\x0A\x1A\x0A"

	request := func(tenantID uint, req *http.Request) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		_, r := gin.CreateTestContext(w)
		r.Use(func(c *gin.Context) {
			c.Set("tenant_id", tenantID)
			c.Header("Vary", "Origin") // what the CORS middleware sends
		})
		r.PUT("/logo", envelope.Handle(h.UploadLogo))
		r.GET("/logo", h.DownloadLogo)
		r.ServeHTTP(w, req)
		return w
	}
	upload := func(tenantID uint, data string) {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, _ := form.CreateFormFile("logo", "logo.png")
		_, _ = part.Write([]byte(data))
		_ = form.Close()
		req := httptest.NewRequest(http.MethodPut, "/logo", &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		if w := request(tenantID, req); w.Code != http.StatusOK {
			t.Fatalf("upload = %d: %s", w.Code, w.Body)
		}
	}
	get := func(tenantID uint, etag string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/logo", nil)
		req.Header.Set("If-None-Match", etag)
		return request(tenantID, req)
	}
	wantImage := func(what string, w *httptest.ResponseRecorder, data string) {
		t.Helper()
		if w.Code != http.StatusOK || w.Body.String() != data || w.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("%s = %d %s %q, want 200 image/png %q", what, w.Code, w.Header().Get("Content-Type"), w.Body, data)
		}
	}

	upload(own.ID, png+"one")
	upload(other.ID, png+"other")
	first := get(own.ID, "")
	wantImage("first load", first, png+"one")
	etag := first.Header().Get("ETag")
	if cc := first.Header().Get("Cache-Control"); cc != "private, no-cache" {
		t.Errorf("Cache-Control = %q: the logo must be revalidated on every load, by the browser only", cc)
	}
	if vary := first.Header().Values("Vary"); len(vary) != 2 || vary[0] != "Origin" || vary[1] != "X-Tenant-Slug" {
		t.Errorf("Vary = %q, want Origin (CORS) and X-Tenant-Slug", vary)
	}

	if w := get(own.ID, etag); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Fatalf("unchanged logo = %d with %d bytes, want an empty 304", w.Code, w.Body.Len())
	}
	wantImage("another clinic with this clinic's ETag", get(other.ID, etag), png+"other")

	upload(own.ID, png+"two") // same length: only the content changed
	wantImage("replaced logo", get(own.ID, etag), png+"two")

	if err := h.db.Model(&own).Update("logo_path", nil).Error; err != nil {
		t.Fatal(err)
	}
	if w := get(own.ID, etag); w.Code != http.StatusNotFound {
		t.Fatalf("removed logo = %d, want 404", w.Code)
	}
}
