package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"pengi-med-saas/core/logger"
	core_middleware "pengi-med-saas/core/middleware"
	user_models "pengi-med-saas/features/users/models"
	"pengi-med-saas/testutils"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// The only test that registers every route together, as the API does on start:
// gin panics there when two routes conflict.
func TestRegisterRoutes_BuildsTheWholeRouter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger.Log = zap.NewNop()
	db := testutils.SetupTestDB(t, &user_models.User{})
	router := gin.New()
	RegisterRoutes(router.Group("/api/v1"), db, nil)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/clinical/patients/follow-up", nil))
	if w.Code == http.StatusNotFound {
		t.Fatal("GET /api/v1/clinical/patients/follow-up = 404, the router was not built as expected")
	}

	// A renamed upload route would silently fall back to the general body limit
	// and refuse its files.
	registered := map[string]bool{}
	for _, route := range router.Routes() {
		registered[route.Method+" "+route.Path] = true
	}
	for _, route := range core_middleware.UploadRoutes() {
		if !registered[route] {
			t.Errorf("body limit for %s, which is not a route", route)
		}
	}
}
