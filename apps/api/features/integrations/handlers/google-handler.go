package integration_handlers

import (
	"net/http"
	"pengi-med-saas/core/config"
	"pengi-med-saas/core/tenantdb"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	google_calendar "pengi-med-saas/core/google"
	integration_models "pengi-med-saas/features/integrations/models"
	auth_middleware "pengi-med-saas/features/users/middleware"
	user_models "pengi-med-saas/features/users/models"
)

type GoogleIntegrationHandler struct {
	db        *gorm.DB
	logger    *zap.Logger
	googleSvc *google_calendar.CalendarService
}

func NewGoogleIntegrationHandler(db *gorm.DB, logger *zap.Logger) *GoogleIntegrationHandler {
	return &GoogleIntegrationHandler{
		db:        db,
		logger:    logger,
		googleSvc: google_calendar.NewCalendarService(),
	}
}

// GetAuthURL returns the Google OAuth authorization URL for the current tenant.
func (h *GoogleIntegrationHandler) GetAuthURL(c *gin.Context) envelope.Response {
	if !h.googleSvc.IsConfigured() {
		return envelope.ErrorResponse(http.StatusServiceUnavailable, "integrations.google.error.not_configured", core_errors.ErrIntegrationNotConfigured)
	}

	userID, _, ok := auth_middleware.GetUserFromContext(c)
	if !ok {
		return envelope.ErrorResponse(http.StatusUnauthorized, "error.unauthorized", core_errors.ErrAuthInvalidRequest)
	}
	state, err := google_calendar.SignState(stateKey(), tenantdb.TenantID(c), c.GetUint("environment_id"), uint(userID), time.Now())
	if err != nil {
		h.logger.Error("Google auth-url: failed to sign state", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	authURL := h.googleSvc.GetAuthURL(state)
	return envelope.SuccessResponse(gin.H{"url": authURL}, "integrations.google.auth.url.success")
}

// GooglePermission is the role permission that opens the Google Calendar
// integration: auth-url, status, disconnect and the callback itself.
const GooglePermission = "MANAGE_CLINIC_SETTINGS"

// stateKey is the secret the OAuth state is signed with (AUTH_KEY, required
// at startup; the state HMAC is domain-separated from the JWTs).
func stateKey() []byte { return []byte(config.Get().AuthKey) }

// Callback handles the OAuth redirect from Google.
// This endpoint is public (no auth middleware): the tenant and the user who
// asked come from the signed, expiring state made by GetAuthURL.
func (h *GoogleIntegrationHandler) Callback(c *gin.Context) {
	frontendURL := config.Get().AppURL

	code := c.Query("code")
	state := c.Query("state")
	if code == "" || state == "" {
		c.Redirect(http.StatusFound, frontendURL+"/settings?google=error")
		return
	}

	st, err := google_calendar.VerifyState(stateKey(), state, time.Now())
	if err != nil {
		h.logger.Warn("Google callback: rejected state", zap.Error(err))
		c.Redirect(http.StatusFound, frontendURL+"/settings?google=error")
		return
	}
	if !h.stillAllowed(st) {
		h.logger.Warn("Google callback: requester no longer allowed",
			zap.Uint("tenant_id", st.TenantID), zap.Uint("environment_id", st.EnvironmentID))
		c.Redirect(http.StatusFound, frontendURL+"/settings?google=error")
		return
	}
	tenant := struct{ ID uint }{ID: st.TenantID}

	token, err := h.googleSvc.ExchangeCode(code)
	if err != nil {
		h.logger.Error("Google callback: token exchange failed", zap.Error(err))
		c.Redirect(http.StatusFound, frontendURL+"/settings?google=error")
		return
	}

	expiry := google_calendar.TokenExpiry(token.ExpiresIn)
	integration := integration_models.TenantIntegration{
		TenantID:           tenant.ID,
		GoogleAccessToken:  token.AccessToken,
		GoogleRefreshToken: token.RefreshToken,
		GoogleTokenExpiry:  &expiry,
		GoogleCalendarID:   "primary",
		GoogleConnected:    true,
	}

	// Upsert by tenant_id
	if err := tenantdb.ForTenant(h.db, tenant.ID).Where(integration_models.TenantIntegration{TenantID: tenant.ID}).
		Assign(integration_models.TenantIntegration{
			GoogleAccessToken:  token.AccessToken,
			GoogleRefreshToken: token.RefreshToken,
			GoogleTokenExpiry:  &expiry,
			GoogleConnected:    true,
		}).
		FirstOrCreate(&integration).Error; err != nil {
		h.logger.Error("Google callback: failed to save integration", zap.Error(err))
		c.Redirect(http.StatusFound, frontendURL+"/settings?google=error")
		return
	}

	// Update tokens if record already existed
	tenantdb.ForTenant(h.db, tenant.ID).Model(&integration).Updates(map[string]interface{}{
		"google_access_token":  token.AccessToken,
		"google_refresh_token": token.RefreshToken,
		"google_token_expiry":  &expiry,
		"google_connected":     true,
	})

	h.logger.Info("Google Calendar connected", zap.Uint("tenant_id", tenant.ID))
	c.Redirect(http.StatusFound, frontendURL+"/settings?google=connected")
}

// stillAllowed re-checks, when Google sends the user back, that the
// Environment that asked still belongs to that user in that tenant's company
// and its role still has GooglePermission.
func (h *GoogleIntegrationHandler) stillAllowed(st google_calendar.OAuthState) bool {
	var count int64
	err := tenantdb.System(h.db).Model(&user_models.Environment{}).
		Joins("JOIN companies ON companies.id = environments.company_id AND companies.deleted_at IS NULL").
		Joins("JOIN tenants ON tenants.id = companies.tenant_id AND tenants.deleted_at IS NULL").
		Joins("JOIN role_permissions ON role_permissions.role_id = environments.role_id").
		Where("environments.id = ? AND environments.user_id = ? AND companies.tenant_id = ? AND role_permissions.permission_id = ?",
			st.EnvironmentID, st.UserID, st.TenantID, GooglePermission).
		Count(&count).Error
	if err != nil {
		h.logger.Error("Google callback: permission re-check failed", zap.Error(err))
		return false
	}
	return count > 0
}

// GetStatus returns the current Google Calendar integration status.
func (h *GoogleIntegrationHandler) GetStatus(c *gin.Context) envelope.Response {

	var integration integration_models.TenantIntegration
	err := tenantdb.For(c, h.db).First(&integration).Error
	if err != nil {
		return envelope.SuccessResponse(gin.H{"connected": false}, "integrations.google.status.success")
	}

	return envelope.SuccessResponse(gin.H{
		"connected":          integration.GoogleConnected,
		"google_calendar_id": integration.GoogleCalendarID,
	}, "integrations.google.status.success")
}

// Disconnect removes the Google Calendar integration for the current tenant.
func (h *GoogleIntegrationHandler) Disconnect(c *gin.Context) envelope.Response {
	tenantID, _ := c.Get("tenant_id")

	var integration integration_models.TenantIntegration
	if err := tenantdb.For(c, h.db).First(&integration).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "integrations.google.error.not_connected", core_errors.ErrIntegrationNotFound)
	}

	expiry := time.Time{}
	if err := tenantdb.For(c, h.db).Model(&integration).Updates(map[string]interface{}{
		"google_access_token":  "",
		"google_refresh_token": "",
		"google_token_expiry":  &expiry,
		"google_connected":     false,
	}).Error; err != nil {
		h.logger.Error("Failed to disconnect Google integration", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	h.logger.Info("Google Calendar disconnected", zap.Uint("tenant_id", tenantID.(uint)))
	return envelope.SuccessResponse(nil, "integrations.google.disconnect.success")
}
