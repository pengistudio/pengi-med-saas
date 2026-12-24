package routes

import (
	"time"

	"pengi-med-saas/core/envelope"
	"pengi-med-saas/core/logger"
	core_middleware "pengi-med-saas/core/middleware"
	subscription_middleware "pengi-med-saas/features/companies/middleware"
	tenant_handlers "pengi-med-saas/features/tenants/handlers"
	tenant_middleware "pengi-med-saas/features/tenants/middleware"
	auth_middleware "pengi-med-saas/features/users/middleware"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

func RegisterTenantRoutes(router *gin.RouterGroup, db *gorm.DB) {
	tenantHandler := tenant_handlers.NewTenantHandler(db, logger.Log, tenantFiles)

	tenantGroup := router.Group("/tenants", auth_middleware.AuthMiddleware(), tenant_middleware.TenantMiddleware(db))
	registerTenantSettingsRoutes(tenantGroup, db, tenantHandler)

	// The display token is the credential of the public waiting-room TV, so
	// viewing or rotating it is account administration: the role must manage
	// team members (admin). Role-only, like the team routes: not a plan feature.
	manageDisplay := subscription_middleware.RequireRolePermission(db, "MANAGE_TEAM_MEMBERS")
	tenantGroup.GET("/display-token", manageDisplay, envelope.Handle(tenantHandler.GetDisplayToken))
	tenantGroup.POST("/display-token", manageDisplay, envelope.Handle(tenantHandler.GenerateDisplayToken))
	// PNG QR of the TV link (APP_URL base), streamed: errors via envelope.Write.
	tenantGroup.GET("/display-token/qr", manageDisplay, tenantHandler.GetDisplayTokenQR)

	// Public — no auth required, validated via display token. 60 requests/min
	// per IP (burst 60): a TV polls every 15 s, a token guesser gets nowhere.
	displayLimiter := core_middleware.NewRateLimiter(rate.Every(time.Minute/60), 60)
	publicGroup := router.Group("/public")
	publicGroup.GET("/appointments/today", displayLimiter.Middleware(), envelope.Handle(tenantHandler.GetTodayAppointmentsPublic))
}

// registerTenantSettingsRoutes mounts the clinic's SRI, logo and UI settings
// on a group that already authenticated the user and bound the tenant.
//
// The plan is loaded only on the routes gated by it (RequirePermission reads it
// from the context and rejects without it). Not on the whole group: the logo
// and settings must keep working with an expired subscription.
func registerTenantSettingsRoutes(tenantGroup *gin.RouterGroup, db *gorm.DB, tenantHandler *tenant_handlers.TenantHandler) {
	// The SRI certificate and the issuer data are the clinic's billing
	// identity: only who manages SRI settings (admin, contador) may replace
	// them. Same check as the SRI settings page.
	plan := subscription_middleware.SubscriptionMiddleware(db)
	manageSri := subscription_middleware.RequirePermission(db, "MANAGE_SRI_SETTINGS")
	tenantGroup.PUT("/sri/signature", plan, manageSri, envelope.Handle(tenantHandler.UploadSignature))
	// The status names the issuer (RUC, razón social, dirección) and the
	// signature state: billing data, so the same check as reading invoices
	// (H11: it used to answer any member of the clinic, on any plan).
	tenantGroup.GET("/sri/status", plan, subscription_middleware.RequirePermission(db, "READ_BILLING"), envelope.Handle(tenantHandler.GetSriStatus))
	// The logo (sidebar and RIDE) is the clinic's brand, not a billing
	// feature: role check only, so a plan without billing can set it too.
	manageBranding := subscription_middleware.RequireRolePermission(db, "MANAGE_CLINIC_BRANDING")
	tenantGroup.PUT("/logo", manageBranding, envelope.Handle(tenantHandler.UploadLogo))
	tenantGroup.GET("/logo", tenantHandler.DownloadLogo)
	// Address, city, phone and email of the clinical documents' letterhead:
	// brand too, same check as the logo.
	tenantGroup.GET("/contact", manageBranding, envelope.Handle(tenantHandler.GetContact))
	tenantGroup.PUT("/contact", manageBranding, envelope.Handle(tenantHandler.UpdateContact))
	tenantGroup.PUT("/sri/info", plan, manageSri, envelope.Handle(tenantHandler.UpdateSriInfo))
	// Moving the clinic to the SRI production environment gives its documents
	// tax effect and the clinic cannot undo it: admin only
	// (PROMOTE_SRI_PRODUCTION, not MANAGE_SRI_SETTINGS, which contador holds).
	tenantGroup.POST("/sri/production", plan, subscription_middleware.RequirePermission(db, "PROMOTE_SRI_PRODUCTION"), envelope.Handle(tenantHandler.PromoteSriProduction))
	tenantGroup.GET("/settings", envelope.Handle(tenantHandler.GetUISettings))
	// The UI settings apply to every user of the clinic (patient table
	// columns, consultation form, diagnosis system): admin only, any plan.
	tenantGroup.PUT("/settings", subscription_middleware.RequireRolePermission(db, "MANAGE_CLINIC_SETTINGS"), envelope.Handle(tenantHandler.UpdateUISettings))
	// Requiring two-step verification for every user is a clinic-wide
	// setting too: same check as the UI settings. The current value travels
	// in the environment payload (tenant.require_mfa).
	tenantGroup.PUT("/security", subscription_middleware.RequireRolePermission(db, "MANAGE_CLINIC_SETTINGS"), envelope.Handle(tenantHandler.UpdateSecuritySettings))
}
