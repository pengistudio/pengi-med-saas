package core_middleware

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestLimitRequestBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var read int64 // what the handler got to read
	var readErr error
	r := gin.New()
	r.Use(LimitRequestBody())
	handler := func(c *gin.Context) {
		read, readErr = io.Copy(io.Discard, c.Request.Body)
		c.Status(http.StatusNoContent)
	}
	r.POST("/api/v1/auth/login", handler)
	r.POST("/api/v1/clinical/patients/:id/attachments", handler)

	const attachment = "/api/v1/clinical/patients/7/attachments"
	for _, tc := range []struct {
		name, path string
		size       int
		chunked    bool // no Content-Length
		code       int
		cut        bool // the handler's read fails at the limit
	}{
		{"at the limit", "/api/v1/auth/login", MaxRequestBody, false, http.StatusNoContent, false},
		{"over the limit", "/api/v1/auth/login", MaxRequestBody + 1, false, http.StatusRequestEntityTooLarge, false},
		{"over the limit, undeclared", "/api/v1/auth/login", 5 * MaxRequestBody, true, http.StatusNoContent, true},
		{"attachment", attachment, 15 << 20, false, http.StatusNoContent, false},
		{"attachment over its limit", attachment, 18 << 20, false, http.StatusRequestEntityTooLarge, false},
		{"unknown route", "/nowhere", MaxRequestBody + 1, false, http.StatusRequestEntityTooLarge, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			read, readErr = 0, nil
			req := httptest.NewRequest(http.MethodPost, tc.path, bytes.NewReader(make([]byte, tc.size)))
			if tc.chunked {
				req.ContentLength = -1
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tc.code {
				t.Fatalf("code = %d, want %d", w.Code, tc.code)
			}
			if tc.cut != (readErr != nil) || read > int64(tc.size) || (tc.cut && read > MaxRequestBody) {
				t.Errorf("handler read %d bytes, err %v; cut = %v", read, readErr, tc.cut)
			}
			if tc.code == http.StatusRequestEntityTooLarge && read != 0 {
				t.Errorf("a refused body was read: %d bytes", read)
			}
		})
	}
}
