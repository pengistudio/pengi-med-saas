package routes

import (
	"time"

	"pengi-med-saas/core/envelope"
	"pengi-med-saas/core/logger"
	core_middleware "pengi-med-saas/core/middleware"
	ai_handlers "pengi-med-saas/features/ai/handlers"
	backoffice_handlers "pengi-med-saas/features/backoffice/handlers"
	backoffice_middleware "pengi-med-saas/features/backoffice/middleware"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

func RegisterBackofficeRoutes(router *gin.RouterGroup, db *gorm.DB) {
	// Audit trail: every route below goes through it, so it has to stay the
	// group all of them hang from.
	router = router.Group("", backoffice_middleware.BackofficeAuditMiddleware(db, logger.Log))
	backofficeAuth := backoffice_middleware.BackofficeAuthMiddleware(db)
	numericIDs := backoffice_middleware.NumericIDs
	backofficeUserHandler := backoffice_handlers.NewBackofficeUserHandler(db, logger.Log)
	backofficeCompanyHandler := backoffice_handlers.NewBackofficeCompanyHandler(db, logger.Log)
	backofficeFeatureHandler := backoffice_handlers.NewBackofficeFeatureHandler(db, logger.Log)
	backofficePlanHandler := backoffice_handlers.NewBackofficePlanHandler(db, logger.Log)
	backofficeSubscriptionHandler := backoffice_handlers.NewBackofficeSubscriptionHandler(db, logger.Log)
	backofficePermissionHandler := backoffice_handlers.NewBackofficePermissionHandler(db, logger.Log)
	backofficeDashboardHandler := backoffice_handlers.NewBackofficeDashboardHandler(db, logger.Log)
	backofficeRoleHandler := backoffice_handlers.NewBackofficeRoleHandler(db, logger.Log)
	backofficeAnnouncementHandler := backoffice_handlers.NewBackofficeAnnouncementHandler(db, logger.Log)
	backofficeAuditHandler := backoffice_handlers.NewBackofficeAuditHandler(db, logger.Log)

	backofficeRoutes := router.Group("/backoffice")
	{
		backofficeRoutes.GET("/permissions", backofficeAuth, envelope.Handle(backofficePermissionHandler.GetPermissions))
		backofficeRoutes.GET("/dashboard", backofficeAuth, envelope.Handle(backofficeDashboardHandler.GetDashboardStats))
		backofficeRoutes.GET("/audit-logs", backofficeAuth, envelope.Handle(backofficeAuditHandler.GetAuditLogs))
	}

	backofficeUserRoutes := router.Group("/backoffice/users", backofficeAuth, numericIDs)
	{
		backofficeUserRoutes.GET("", envelope.Handle(backofficeUserHandler.GetUsers))
		backofficeUserRoutes.GET("/:id", envelope.Handle(backofficeUserHandler.GetUserByID))
		backofficeUserRoutes.POST("", envelope.Handle(backofficeUserHandler.CreateUser))
		backofficeUserRoutes.PUT("/:id", envelope.Handle(backofficeUserHandler.UpdateUser))
		backofficeUserRoutes.DELETE("/:id", envelope.Handle(backofficeUserHandler.DeleteUser))
		// Recovery of a locked-out admin by another admin (never oneself).
		backofficeUserRoutes.POST("/:id/2fa/reset", envelope.Handle(backofficeUserHandler.ResetBackofficeUserTwoFactor))
		backofficeUserRoutes.POST("/:id/passkeys/reset", envelope.Handle(backofficeUserHandler.ResetBackofficeUserPasskeys))
	}

	// The signed-in admin's own second factors.
	backofficeMeRoutes := router.Group("/backoffice/me", backofficeAuth, numericIDs)
	{
		backofficeMeRoutes.GET("/2fa", envelope.Handle(backofficeUserHandler.GetTwoFactorStatus))
		backofficeMeRoutes.POST("/2fa/setup", envelope.Handle(backofficeUserHandler.SetupTwoFactor))
		backofficeMeRoutes.POST("/2fa/enable", envelope.Handle(backofficeUserHandler.EnableTwoFactor))
		backofficeMeRoutes.POST("/2fa/disable", envelope.Handle(backofficeUserHandler.DisableTwoFactor))
		backofficeMeRoutes.POST("/2fa/recovery-codes", envelope.Handle(backofficeUserHandler.RegenerateRecoveryCodes))
		backofficeMeRoutes.GET("/passkeys", envelope.Handle(backofficeUserHandler.ListPasskeys))
		backofficeMeRoutes.POST("/passkeys/register/begin", envelope.Handle(backofficeUserHandler.BeginPasskeyRegistration))
		backofficeMeRoutes.POST("/passkeys/register/finish", envelope.Handle(backofficeUserHandler.FinishPasskeyRegistration))
		backofficeMeRoutes.DELETE("/passkeys/:id", envelope.Handle(backofficeUserHandler.DeletePasskey))
	}

	authLimiter := core_middleware.NewRateLimiter(rate.Every(time.Minute/15), 15)
	backofficeAuthRoutes := router.Group("/backoffice/auth", authLimiter.Middleware())
	{
		backofficeAuthRoutes.POST("/login", envelope.Handle(backofficeUserHandler.Login))
		backofficeAuthRoutes.POST("/login/2fa", envelope.Handle(backofficeUserHandler.LoginTwoFactor))
		backofficeAuthRoutes.POST("/passkey/begin", envelope.Handle(backofficeUserHandler.BeginPasskeyLogin))
		backofficeAuthRoutes.POST("/passkey/login", envelope.Handle(backofficeUserHandler.FinishPasskeyLogin))
		// Forced enrollment: only with the enrollment token of a login whose
		// password step passed for an admin without a second factor.
		backofficeAuthRoutes.POST("/enroll/totp/begin", envelope.Handle(backofficeUserHandler.EnrollTOTPBegin))
		backofficeAuthRoutes.POST("/enroll/totp/finish", envelope.Handle(backofficeUserHandler.EnrollTOTPFinish))
		backofficeAuthRoutes.POST("/enroll/passkey/begin", envelope.Handle(backofficeUserHandler.EnrollPasskeyBegin))
		backofficeAuthRoutes.POST("/enroll/passkey/finish", envelope.Handle(backofficeUserHandler.EnrollPasskeyFinish))
		backofficeAuthRoutes.POST("/refresh", envelope.Handle(backofficeUserHandler.RefreshAuthToken))
		backofficeAuthRoutes.POST("/logout", envelope.Handle(backofficeUserHandler.Logout))
	}

	backofficeCompanyRoutes := router.Group("/backoffice/companies", backofficeAuth, numericIDs)
	{
		backofficeCompanyRoutes.GET("", envelope.Handle(backofficeCompanyHandler.GetCompanies))
		backofficeCompanyRoutes.GET("/:id", envelope.Handle(backofficeCompanyHandler.GetCompanyByID))
		backofficeCompanyRoutes.POST("", envelope.Handle(backofficeCompanyHandler.CreateCompany))
		backofficeCompanyRoutes.POST("/register-token", envelope.Handle(backofficeCompanyHandler.GenerateCompanyRegisterToken))
		backofficeCompanyRoutes.PUT("/:id", envelope.Handle(backofficeCompanyHandler.UpdateCompany))
		backofficeCompanyRoutes.PUT("/:id/sri-environment", envelope.Handle(backofficeCompanyHandler.UpdateSriEnvironment))
		backofficeCompanyRoutes.DELETE("/:id", envelope.Handle(backofficeCompanyHandler.DeleteCompany))
		backofficeCompanyRoutes.GET("/:id/signup-token", envelope.Handle(backofficeCompanyHandler.GenerateCompanySignupToken))
		backofficeCompanyRoutes.GET("/:id/users", envelope.Handle(backofficeCompanyHandler.GetCompanyUsers))
		backofficeCompanyRoutes.PUT("/:id/users/:user_id", envelope.Handle(backofficeCompanyHandler.UpdateCompanyUser))
		backofficeCompanyRoutes.GET("/:id/users/:user_id/password-reset-link", envelope.Handle(backofficeCompanyHandler.GenerateUserPasswordResetLink))
		backofficeCompanyRoutes.POST("/:id/users/:user_id/unlock", envelope.Handle(backofficeCompanyHandler.UnlockCompanyUser))
		backofficeCompanyRoutes.POST("/:id/users/:user_id/2fa/reset", envelope.Handle(backofficeCompanyHandler.ResetCompanyUserTwoFactor))
		backofficeCompanyRoutes.POST("/:id/users/:user_id/passkeys/reset", envelope.Handle(backofficeCompanyHandler.ResetCompanyUserPasskeys))
		backofficeCompanyRoutes.DELETE("/:id/users/:user_id", envelope.Handle(backofficeCompanyHandler.DeleteCompanyUser))
	}

	backofficeAnnouncementRoutes := router.Group("/backoffice/announcements", backofficeAuth, numericIDs)
	{
		backofficeAnnouncementRoutes.GET("", envelope.Handle(backofficeAnnouncementHandler.GetAnnouncements))
		backofficeAnnouncementRoutes.POST("", envelope.Handle(backofficeAnnouncementHandler.CreateAnnouncement))
		backofficeAnnouncementRoutes.POST("/:id/cancel", envelope.Handle(backofficeAnnouncementHandler.CancelAnnouncement))
	}

	// AI: model and prices per function, usage with tokens and cost.
	backofficeAIHandler := ai_handlers.NewBackofficeAIHandler(db, logger.Log)
	backofficeAIRoutes := router.Group("/backoffice/ai", backofficeAuth, numericIDs)
	{
		backofficeAIRoutes.GET("/settings", envelope.Handle(backofficeAIHandler.GetSettings))
		backofficeAIRoutes.PUT("/settings", envelope.Handle(backofficeAIHandler.UpdateSettings))
		backofficeAIRoutes.GET("/usage", envelope.Handle(backofficeAIHandler.GetUsage))
	}

	backofficeRoleRoutes := router.Group("/backoffice/roles", backofficeAuth, numericIDs)
	{
		backofficeRoleRoutes.GET("", envelope.Handle(backofficeRoleHandler.GetRoles))
		backofficeRoleRoutes.GET("/:id", envelope.Handle(backofficeRoleHandler.GetRoleByID))
		backofficeRoleRoutes.POST("", envelope.Handle(backofficeRoleHandler.CreateRole))
		backofficeRoleRoutes.PUT("/:id", envelope.Handle(backofficeRoleHandler.UpdateRole))
		backofficeRoleRoutes.DELETE("/:id", envelope.Handle(backofficeRoleHandler.DeleteRole))
	}

	backofficeFeatureRoutes := router.Group("/backoffice/features", backofficeAuth, numericIDs)
	{
		backofficeFeatureRoutes.GET("", envelope.Handle(backofficeFeatureHandler.GetFeatures))
		backofficeFeatureRoutes.GET("/:id", envelope.Handle(backofficeFeatureHandler.GetFeatureByID))
		backofficeFeatureRoutes.POST("", envelope.Handle(backofficeFeatureHandler.CreateFeature))
		backofficeFeatureRoutes.PUT("/:id", envelope.Handle(backofficeFeatureHandler.UpdateFeature))
		backofficeFeatureRoutes.DELETE("/:id", envelope.Handle(backofficeFeatureHandler.DeleteFeature))
	}

	backofficePlanRoutes := router.Group("/backoffice/plans", backofficeAuth, numericIDs)
	{
		backofficePlanRoutes.GET("", envelope.Handle(backofficePlanHandler.GetPlans))
		backofficePlanRoutes.GET("/:id", envelope.Handle(backofficePlanHandler.GetPlanByID))
		backofficePlanRoutes.POST("", envelope.Handle(backofficePlanHandler.CreatePlan))
		backofficePlanRoutes.PUT("/:id", envelope.Handle(backofficePlanHandler.UpdatePlan))
		backofficePlanRoutes.DELETE("/:id", envelope.Handle(backofficePlanHandler.DeletePlan))
	}

	backofficePaymentHandler := backoffice_handlers.NewBackofficePaymentHandler(db, logger.Log)
	backofficePaymentRoutes := router.Group("/backoffice/payments", backofficeAuth, numericIDs)
	{
		backofficePaymentRoutes.POST("/generate", envelope.Handle(backofficePaymentHandler.GeneratePayments))
		backofficePaymentRoutes.GET("", envelope.Handle(backofficePaymentHandler.GetPayments))
	}

	backofficeSubscriptionRoutes := router.Group("/backoffice/subscriptions", backofficeAuth, numericIDs)
	{
		backofficeSubscriptionRoutes.GET("", envelope.Handle(backofficeSubscriptionHandler.GetSubscriptions))
		backofficeSubscriptionRoutes.GET("/:id", envelope.Handle(backofficeSubscriptionHandler.GetSubscriptionByID))
		backofficeSubscriptionRoutes.POST("", envelope.Handle(backofficeSubscriptionHandler.CreateSubscription))
		backofficeSubscriptionRoutes.PUT("/:id", envelope.Handle(backofficeSubscriptionHandler.UpdateSubscription))
		backofficeSubscriptionRoutes.DELETE("/:id", envelope.Handle(backofficeSubscriptionHandler.DeleteSubscription))
	}
}
