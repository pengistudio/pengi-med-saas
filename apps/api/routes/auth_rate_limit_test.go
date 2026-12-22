package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"pengi-med-saas/core/logger"
	user_models "pengi-med-saas/features/users/models"
	"pengi-med-saas/testutils"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func newAuthRateLimitRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	logger.Log = zap.NewNop()
	db := testutils.SetupTestDB(t, &user_models.User{}, &user_models.RefreshToken{}, &user_models.WebAuthnChallenge{})
	router := gin.New()
	RegisterUserRoutes(router.Group(""), db)
	return router
}

// postFrom answers the status of a POST from an IP. The empty JSON body makes
// /auth/login answer 400 before the per-account lockout, which also answers
// 429: here every 429 comes from the IP limiter.
func postFrom(router *gin.Engine, ip, path string) int {
	req := httptest.NewRequest(http.MethodPost, path, nil)
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = ip + ":1234"
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w.Code
}

// exhaust posts until the route answers 429 and checks that it let through
// perMinute requests, plus what the bucket refilled while the test ran.
func exhaust(t *testing.T, router *gin.Engine, ip, path string, perMinute int) {
	t.Helper()
	start := time.Now()
	for allowed := 0; ; allowed++ {
		if postFrom(router, ip, path) == http.StatusTooManyRequests {
			if allowed < perMinute {
				t.Fatalf("POST %s limited after %d requests, want %d", path, allowed, perMinute)
			}
			return
		}
		refilled := int(time.Since(start).Minutes() * float64(perMinute))
		if allowed+1 > perMinute+refilled+1 {
			t.Fatalf("POST %s let %d requests through, want a limit of %d/min", path, allowed+1, perMinute)
		}
	}
}

const (
	clinicIP         = "203.0.113.10"
	loginPath        = "/auth/login"
	passkeyBeginPath = "/auth/passkey/begin"
	refreshPath      = "/auth/refresh"
)

// A clinic shares one public IP: failed logins must not stop the login page
// from loading its passkey challenge, nor sign working users out.
func TestAuthRateLimit_SharedLimitDoesNotBlockBeginOrRefresh(t *testing.T) {
	router := newAuthRateLimitRouter(t)
	exhaust(t, router, clinicIP, loginPath, 15)

	// Each has its full allowance left, not just one request.
	exhaust(t, router, clinicIP, passkeyBeginPath, 60)
	exhaust(t, router, clinicIP, refreshPath, 60)
}

func TestAuthRateLimit_BeginAndRefreshDoNotSpendTheSharedLimit(t *testing.T) {
	router := newAuthRateLimitRouter(t)
	exhaust(t, router, clinicIP, passkeyBeginPath, 60)
	exhaust(t, router, clinicIP, refreshPath, 60)

	exhaust(t, router, clinicIP, loginPath, 15)
}

// The endpoints that check a password, a code or a passkey keep one bucket
// between them.
func TestAuthRateLimit_SensitiveRoutesShareOneLimit(t *testing.T) {
	for _, path := range []string{
		"/auth/register",
		"/auth/signup/company",
		"/auth/signup/company/join",
		"/auth/login/2fa",
		"/auth/passkey/login",
		"/auth/logout",
		"/auth/forgot-password",
		"/auth/reset-password",
		"/users/change-password",
		"/users/me/2fa/setup",
		"/users/me/2fa/enable",
		"/users/me/2fa/disable",
		"/users/me/2fa/recovery-codes",
		"/users/me/passkeys/register/begin",
		"/users/me/passkeys/register/finish",
	} {
		t.Run(path, func(t *testing.T) {
			router := newAuthRateLimitRouter(t)
			exhaust(t, router, clinicIP, loginPath, 15)
			if code := postFrom(router, clinicIP, path); code != http.StatusTooManyRequests {
				t.Errorf("POST %s with the shared limit spent = %d, want 429", path, code)
			}
			if code := postFrom(router, "203.0.113.11", path); code == http.StatusTooManyRequests {
				t.Errorf("POST %s from another IP = 429, want its own allowance", path)
			}
		})
	}
}
