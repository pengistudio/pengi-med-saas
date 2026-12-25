package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"pengi-med-saas/core/logger"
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
	RegisterRoutes(router.Group(""), db, nil)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/clinical/patients/follow-up", nil))
	if w.Code == http.StatusNotFound {
		t.Fatal("GET /clinical/patients/follow-up = 404, the router was not built as expected")
	}
}
