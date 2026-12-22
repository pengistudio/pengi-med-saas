package user_handlers

import (
	"errors"
	"fmt"
	"net/http"
	"pengi-med-saas/core/config"
	"pengi-med-saas/core/tenantdb"
	clinical_services "pengi-med-saas/features/clinical/services"
	"strings"
	"time"

	"pengi-med-saas/core/auth"
	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/mailer"
	"pengi-med-saas/core/utils"
	subscription_middleware "pengi-med-saas/features/companies/middleware"
	company_models "pengi-med-saas/features/companies/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	role_data "pengi-med-saas/features/users/data"
	user_dto "pengi-med-saas/features/users/dto"
	auth_middleware "pengi-med-saas/features/users/middleware"
	user_models "pengi-med-saas/features/users/models"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type UserHandler struct {
	db     *gorm.DB
	logger *zap.Logger
	// lockout locks an account after repeated wrong passwords (the route
	// limits per IP).
	lockout accountLockout
	// unknownLogins answers like lockout for usernames that don't exist, so
	// a 429 doesn't by itself tell an existing account from a typo. In
	// memory, per instance.
	unknownLogins *auth.LoginLimiter
	// now is the clock TOTP codes and mfa tokens are checked against
	// (replaced in tests).
	now func() time.Time
	// notifySecurity emails the user about a sensitive event on their
	// account (replaced in tests).
	notifySecurity func(user user_models.User, event securityEvent, c *gin.Context)
}

func NewUserHandler(db *gorm.DB, logger *zap.Logger) *UserHandler {
	lockout := newAccountLockout()
	return &UserHandler{
		db:            tenantdb.System(db),
		logger:        logger,
		lockout:       lockout,
		unknownLogins: lockout.unknownUserLimiter(),
		now:           time.Now,

		notifySecurity: newSecurityAlertSender(logger),
	}
}

func (h *UserHandler) Login(c *gin.Context) envelope.Response {
	// 0) Bind
	var user user_dto.LoginDTO
	if err := c.ShouldBind(&user); err != nil {
		h.logger.Error("Invalid login request", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrInvalidRequest)
	}

	// 1) Buscar usuario (por nombre de usuario o correo)
	foundUser, err := findUserByLogin(h.db.Omit("password"), user.UserName)
	if err != nil {
		if h.lockout.enabled() && h.unknownLogins.Blocked(user.UserName) {
			return accountLockedResponse()
		}
		h.unknownLogins.Failed(user.UserName)
		h.logger.Warn("Failed to find user", zap.Error(err))
		return envelope.ErrorResponse(http.StatusUnauthorized, "auth.invalid_credentials", core_errors.ErrAuthInvalidCredentials)
	}

	// 2) Validar credenciales, bajo el bloqueo por cuenta (username y correo
	// comparten el mismo contador: vive en la fila del usuario).
	foundUser.Password = user.Password
	if err := h.lockout.check(h.db, h.logger, foundUser.ID, func() bool {
		return foundUser.ValidateCredentials(h.db) == nil
	}); err != nil {
		switch {
		case errors.Is(err, errAccountLocked):
			h.logger.Warn("Login refused: account locked", zap.Uint("user_id", foundUser.ID))
			return accountLockedResponse()
		case errors.Is(err, errWrongPassword):
			h.logger.Warn("Failed login attempt", zap.Uint("user_id", foundUser.ID))
			return envelope.ErrorResponse(http.StatusUnauthorized, "auth.invalid_credentials", core_errors.ErrAuthInvalidCredentials)
		default:
			h.logger.Error("Login: failed to check credentials", zap.Uint("user_id", foundUser.ID), zap.Error(err))
			return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
		}
	}

	// 2.5) Verificar email
	if !foundUser.EmailVerified {
		return envelope.ErrorResponse(http.StatusForbidden, "auth.login.email_not_verified", core_errors.ErrAuthEmailNotVerified)
	}

	// Antes del reto 2FA: su token queda atado al hash guardado.
	h.rehashPassword(&foundUser, user.Password)

	// 2.6) Con 2FA, la contraseña sola no abre sesión: ni tokens ni cookie de
	// refresh hasta que pase el segundo factor (POST /auth/login/2fa).
	if foundUser.TwoFactorEnabled {
		return h.twoFactorChallenge(foundUser)
	}

	// 3) Generar tokens y familia de refresh token (rotación) — setea la cookie
	data, errResp := h.issueSession(c, foundUser)
	if errResp != nil {
		return *errResp
	}

	h.logger.Info("User logged in successfully", zap.String("username", foundUser.UserName))
	return envelope.SuccessResponse(data, "login.successful")
}

// issueSession is what a completed sign-in returns: access token, a new
// refresh-token family (sets the refresh_token cookie) and an exchange token.
// The only place a clinic session starts besides refresh rotation; callers
// must have checked the password and, for 2FA users, the second factor.
func (h *UserHandler) issueSession(c *gin.Context, user user_models.User) (gin.H, *envelope.Response) {
	fail := func() (gin.H, *envelope.Response) {
		resp := envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrAuthTokenGenerateError)
		return nil, &resp
	}
	// The session's login time (auth_time): what makes it fresh for a while
	// (see sessionIsFresh). Refresh rotation copies it, never renews it.
	authTime := h.now()
	token, err := auth.GenerateSessionToken(user.UserName, int64(user.ID), authTime)
	if err != nil {
		return fail()
	}
	if err := IssueRefreshFamily(h.db, user.ID, user.UserName, authTime, c); err != nil {
		h.logger.Error("Failed to issue refresh token family", zap.Error(err))
		return fail()
	}
	exchangeToken, err := auth.GenerateExchangeToken(user.UserName, int64(user.ID))
	if err != nil {
		return fail()
	}
	return gin.H{
		"token":          token,
		"exchange_token": exchangeToken,
		"user_id":        user.ID,
	}, nil
}

func (h *UserHandler) RefreshAuthToken(c *gin.Context) envelope.Response {
	refreshToken, err := c.Cookie("refresh_token")
	if err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrAuthInvalidRefreshToken)
	}

	token, err := RotateRefreshToken(h.db, refreshToken, c, h.logger)
	if err != nil {
		switch {
		case errors.Is(err, ErrRefreshTokenReused):
			return envelope.ErrorResponse(http.StatusUnauthorized, "auth.refresh.reused", core_errors.ErrAuthRefreshTokenReused)
		case errors.Is(err, ErrRefreshTokenRevoked):
			return envelope.ErrorResponse(http.StatusUnauthorized, "auth.refresh.revoked", core_errors.ErrAuthSessionRevoked)
		case errors.Is(err, ErrRefreshTokenInvalid):
			return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrAuthInvalidRefreshToken)
		default:
			h.logger.Error("Failed to rotate refresh token", zap.Error(err))
			return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrAuthTokenGenerateError)
		}
	}

	h.logger.Info("Token refreshed successfully")
	return envelope.SuccessResponse(gin.H{"token": token}, "auth.token.refresh.success")
}

// Logout revokes the current refresh-token family server-side and clears
// the cookie. It never errors out to the caller — a missing/already-invalid
// cookie still results in a clean logged-out state client-side.
func (h *UserHandler) Logout(c *gin.Context) envelope.Response {
	refreshToken, err := c.Cookie("refresh_token")
	if err == nil {
		if claims, parseErr := auth.ValidateRefreshToken(refreshToken); parseErr == nil && claims.FamilyID != "" {
			if revokeErr := RevokeFamily(h.db, claims.FamilyID); revokeErr != nil {
				h.logger.Error("Failed to revoke refresh token family on logout", zap.Error(revokeErr))
			}
		}
	}
	auth.ClearRefreshTokenCookie(c)
	h.logger.Info("User logged out")
	return envelope.SuccessResponse(nil, "auth.logout.success")
}

// SignUpWithCompanyToken registers a new user using a company signup token.
// It validates the token, creates the user, and links them to the company
// via an Environment record.
func (h *UserHandler) SignUpWithCompanyToken(c *gin.Context) envelope.Response {
	var req user_dto.CompanySignupDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		h.logger.Error("Invalid company signup request", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrInvalidRequest)
	}

	// 1) Validate the signup token
	companyID, roleID, err := auth.ParseCompanySignupToken(req.Token)
	if err != nil {
		h.logger.Warn("Invalid company signup token", zap.Error(err))
		return envelope.ErrorResponse(http.StatusUnauthorized, "auth.signup.company.invalid_token", core_errors.ErrAuthInvalidSignupToken)
	}

	// 2) Verify the company exists
	var company company_models.Company
	if err := h.db.First(&company, companyID).Error; err != nil {
		h.logger.Error("Company not found for signup", zap.Uint("company_id", companyID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "company.not_found", core_errors.ErrCompanyNotFound)
	}

	// 3) Check max_users plan limit
	var envCount int64
	h.db.Model(&user_models.Environment{}).Where("company_id = ?", company.ID).Count(&envCount)
	if subscription_middleware.ExceedsPlanLimit(h.db, company.ID, "max_users", envCount) {
		return envelope.ErrorResponse(http.StatusForbidden, "plan.limit.users", core_errors.ErrPlanLimitUsers)
	}

	// 4) Check if username or email already exist
	var existingUser user_models.User
	if err := h.db.Where("user_name = ?", req.UserName).First(&existingUser).Error; err == nil {
		return envelope.ErrorResponse(http.StatusConflict, "auth.register.username_taken", core_errors.ErrAuthUsernameTaken)
	}
	if err := h.db.Where("email = ?", req.Email).First(&existingUser).Error; err == nil {
		return envelope.ErrorResponse(http.StatusConflict, "auth.register.email_taken", core_errors.ErrAuthEmailTaken)
	}

	// 5) Resolve the role: use token's role_id if set, otherwise fall back to admin
	var defaultRole user_models.Role
	if roleID != 0 {
		if err := h.db.First(&defaultRole, roleID).Error; err != nil {
			h.logger.Warn("Role from token not found, falling back to admin", zap.Uint("role_id", roleID))
			roleID = 0
		}
	}
	if roleID == 0 {
		if err := h.db.Where("role = ?", "admin").First(&defaultRole).Error; err != nil {
			if err := h.db.First(&defaultRole).Error; err != nil {
				h.logger.Error("No roles available", zap.Error(err))
				return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
			}
		}
	}

	// 6) Create user + environment in a transaction
	var newUser user_models.User
	txErr := h.db.Transaction(func(tx *gorm.DB) error {
		newUser = user_models.User{
			UserName:      req.UserName,
			Email:         req.Email,
			Password:      req.Password,
			EmailVerified: false,
		}
		if err := newUser.Save(tx); err != nil {
			return err
		}

		env := user_models.Environment{
			UserID:    newUser.ID,
			Name:      req.Name,
			RoleID:    defaultRole.ID,
			CompanyID: company.ID,
		}
		if err := tx.Create(&env).Error; err != nil {
			return err
		}

		return nil
	})

	if txErr != nil {
		h.logger.Error("Failed to create user with company token", zap.Error(txErr))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrAuthUserCreateError)
	}

	// Send verification email (non-blocking) — without this the invited user
	// can never pass the EmailVerified check in Login.
	verificationToken, tokenErr := auth.GenerateEmailVerificationToken(newUser.ID)
	if tokenErr != nil {
		h.logger.Error("Failed to generate verification token", zap.Error(tokenErr))
	} else {
		frontendURL := config.Get().AppURL
		verificationURL := fmt.Sprintf("%s/verify-email?token=%s", frontendURL, verificationToken)
		go func() {
			m := mailer.NewMailer()
			if err := m.SendEmailVerification(newUser.Email, verificationURL); err != nil {
				h.logger.Error("Failed to send verification email",
					zap.String("email", newUser.Email),
					zap.Error(err))
			}
		}()
	}

	h.logger.Info("User registered via company signup token",
		zap.String("username", newUser.UserName),
		zap.Uint("company_id", companyID),
	)
	return envelope.SuccessResponse(gin.H{
		"user_id":  newUser.ID,
		"username": newUser.UserName,
		"email":    newUser.Email,
	}, "user.company_signup.success")
}

// CheckCompanySignupEmail lets the invite-link signup page know, before showing
// any form, whether the entered email already belongs to a Gentoo account.
func (h *UserHandler) CheckCompanySignupEmail(c *gin.Context) envelope.Response {
	token := c.Query("token")
	email := c.Query("email")
	if token == "" || email == "" {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrInvalidRequest)
	}

	if _, _, err := auth.ParseCompanySignupToken(token); err != nil {
		h.logger.Warn("Invalid company signup token on email check", zap.Error(err))
		return envelope.ErrorResponse(http.StatusUnauthorized, "auth.signup.company.invalid_token", core_errors.ErrAuthInvalidSignupToken)
	}

	var existingUser user_models.User
	exists := h.db.Where("email = ?", email).First(&existingUser).Error == nil

	return envelope.SuccessResponse(gin.H{
		"exists": exists,
	}, "user.company_signup.check_email.success")
}

// JoinCompanyWithExistingAccount links an already-existing user to a company via
// a signup token, without creating a duplicate User row. It confirms the
// caller owns the account by validating their password, then attaches a new
// Environment and logs them in (same response shape as Login).
func (h *UserHandler) JoinCompanyWithExistingAccount(c *gin.Context) envelope.Response {
	var req user_dto.JoinExistingCompanyDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		h.logger.Error("Invalid join-company request", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrInvalidRequest)
	}

	companyID, roleID, err := auth.ParseCompanySignupToken(req.Token)
	if err != nil {
		h.logger.Warn("Invalid company signup token on join", zap.Error(err))
		return envelope.ErrorResponse(http.StatusUnauthorized, "auth.signup.company.invalid_token", core_errors.ErrAuthInvalidSignupToken)
	}

	var company company_models.Company
	if err := h.db.First(&company, companyID).Error; err != nil {
		h.logger.Error("Company not found for join", zap.Uint("company_id", companyID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "company.not_found", core_errors.ErrCompanyNotFound)
	}

	var envCount int64
	h.db.Model(&user_models.Environment{}).Where("company_id = ?", company.ID).Count(&envCount)
	if subscription_middleware.ExceedsPlanLimit(h.db, company.ID, "max_users", envCount) {
		return envelope.ErrorResponse(http.StatusForbidden, "plan.limit.users", core_errors.ErrPlanLimitUsers)
	}

	var foundUser user_models.User
	if err := h.db.Where("email = ?", req.Email).First(&foundUser).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "auth.signup.company.email_not_found", core_errors.ErrUserNotFound)
	}

	// Same account lockout as login: this is a password check too.
	if err := h.lockout.check(h.db, h.logger, foundUser.ID, func() bool {
		return auth.CompareHashAndPassword(foundUser.Password, req.Password)
	}); err != nil {
		switch {
		case errors.Is(err, errAccountLocked):
			h.logger.Warn("Join company refused: account locked", zap.Uint("user_id", foundUser.ID))
			return accountLockedResponse()
		case errors.Is(err, errWrongPassword):
			h.logger.Warn("Failed join-company password check", zap.Uint("user_id", foundUser.ID))
			return envelope.ErrorResponse(http.StatusUnauthorized, "auth.invalid_credentials", core_errors.ErrAuthInvalidCredentials)
		default:
			h.logger.Error("Join company: failed to check password", zap.Uint("user_id", foundUser.ID), zap.Error(err))
			return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
		}
	}

	var existingEnv user_models.Environment
	if err := h.db.Where("user_id = ? AND company_id = ?", foundUser.ID, company.ID).First(&existingEnv).Error; err == nil {
		return envelope.ErrorResponse(http.StatusConflict, "company.team.already_member", core_errors.ErrTeamAlreadyMember)
	}

	var defaultRole user_models.Role
	if roleID != 0 {
		if err := h.db.First(&defaultRole, roleID).Error; err != nil {
			h.logger.Warn("Role from token not found, falling back to admin", zap.Uint("role_id", roleID))
			roleID = 0
		}
	}
	if roleID == 0 {
		if err := h.db.Where("role = ?", "admin").First(&defaultRole).Error; err != nil {
			if err := h.db.First(&defaultRole).Error; err != nil {
				h.logger.Error("No roles available", zap.Error(err))
				return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
			}
		}
	}

	env := user_models.Environment{
		UserID:    foundUser.ID,
		Name:      company.LegalName,
		RoleID:    defaultRole.ID,
		CompanyID: company.ID,
	}
	if err := h.db.Create(&env).Error; err != nil {
		h.logger.Error("Failed to create environment for existing user", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	h.logger.Info("Existing user joined company via signup token",
		zap.Uint("user_id", foundUser.ID),
		zap.Uint("company_id", companyID),
	)

	// The membership is created either way; with 2FA the session waits for
	// the second factor, exactly as on /auth/login.
	if foundUser.TwoFactorEnabled {
		return h.twoFactorChallenge(foundUser)
	}

	data, errResp := h.issueSession(c, foundUser)
	if errResp != nil {
		return *errResp
	}
	return envelope.SuccessResponse(data, "user.company_signup.join.success")
}

// Register creates a new company account atomically: Tenant + Company + Role + User + Environment + Subscription.
// The account is inactive until the user verifies their email.
// Requires a company register token issued from the backoffice.
func (h *UserHandler) Register(c *gin.Context) envelope.Response {
	var req user_dto.SelfRegisterDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrAuthInvalidRequest)
	}

	if err := auth.ParseCompanyRegisterToken(req.Token); err != nil {
		h.logger.Warn("Invalid company register token", zap.Error(err))
		return envelope.ErrorResponse(http.StatusUnauthorized, "auth.register.invalid_token", core_errors.ErrAuthInvalidSignupToken)
	}

	// Check uniqueness before transaction
	var emailCheck user_models.User
	if err := h.db.Where("email = ?", req.Email).First(&emailCheck).Error; err == nil {
		return envelope.ErrorResponse(http.StatusConflict, "auth.register.email_taken", core_errors.ErrAuthEmailTaken)
	}
	var usernameCheck user_models.User
	if err := h.db.Where("user_name = ?", req.Username).First(&usernameCheck).Error; err == nil {
		return envelope.ErrorResponse(http.StatusConflict, "auth.register.username_taken", core_errors.ErrAuthUsernameTaken)
	}

	// Generate unique slug
	baseSlug := utils.GenerateSlug(req.CompanyName)
	slug := baseSlug
	for i := 1; ; i++ {
		var existing tenant_models.Tenant
		if err := h.db.Where("slug = ?", slug).First(&existing).Error; err != nil {
			break
		}
		slug = fmt.Sprintf("%s-%d", baseSlug, i)
	}

	var newUser user_models.User
	txErr := h.db.Transaction(func(tx *gorm.DB) error {
		// 1. Tenant
		newTenant := tenant_models.Tenant{
			Name:         req.CompanyName,
			Slug:         slug,
			TradeName:    req.CompanyName,
			DisplayToken: tenant_models.NewDisplayToken(),
		}
		if err := tx.Create(&newTenant).Error; err != nil {
			return fmt.Errorf("tenant: %w", err)
		}
		if err := clinical_services.SeedExamCatalog(tx, newTenant.ID); err != nil {
			return fmt.Errorf("exam catalog: %w", err)
		}

		// 2. Company
		newCompany := company_models.Company{
			LegalName: req.CompanyName,
			TradeName: req.CompanyName,
			PlanCode:  "TRIAL",
			TenantID:  newTenant.ID,
		}
		if err := tx.Create(&newCompany).Error; err != nil {
			return fmt.Errorf("company: %w", err)
		}

		// 3. Look up the canonical global admin role (shared by all tenants —
		// it already carries every permission via the role-seeding migration).
		var adminRole user_models.Role
		if err := tx.Where(user_models.Role{Role: role_data.RoleAdmin}).First(&adminRole).Error; err != nil {
			return fmt.Errorf("canonical admin role not found: %w", err)
		}

		// 5. User
		newUser = user_models.User{
			UserName:      req.Username,
			Email:         req.Email,
			Password:      req.Password,
			EmailVerified: false,
		}
		if err := newUser.Save(tx); err != nil {
			return fmt.Errorf("user: %w", err)
		}

		if err := tx.Model(&newCompany).Update("owner_user_id", newUser.ID).Error; err != nil {
			return fmt.Errorf("company owner: %w", err)
		}

		// 6. Environment (link user → company)
		env := user_models.Environment{
			UserID:    newUser.ID,
			Name:      req.CompanyName,
			RoleID:    adminRole.ID,
			CompanyID: newCompany.ID,
		}
		if err := tx.Create(&env).Error; err != nil {
			return fmt.Errorf("environment: %w", err)
		}

		// 7. TRIAL subscription (14 days)
		subscription := company_models.Subscription{
			Status:    "active",
			PlanCode:  "TRIAL",
			ExpiresAt: time.Now().Add(14 * 24 * time.Hour),
			CompanyID: newCompany.ID,
		}
		if err := tx.Create(&subscription).Error; err != nil {
			return fmt.Errorf("subscription: %w", err)
		}

		return nil
	})

	if txErr != nil {
		h.logger.Error("Registration transaction failed", zap.Error(txErr))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	// Send verification email (non-blocking)
	verificationToken, tokenErr := auth.GenerateEmailVerificationToken(newUser.ID)
	if tokenErr != nil {
		h.logger.Error("Failed to generate verification token", zap.Error(tokenErr))
	} else {
		frontendURL := config.Get().AppURL
		verificationURL := fmt.Sprintf("%s/verify-email?token=%s", frontendURL, verificationToken)
		go func() {
			m := mailer.NewMailer()
			if err := m.SendEmailVerification(newUser.Email, verificationURL); err != nil {
				h.logger.Error("Failed to send verification email",
					zap.String("email", newUser.Email),
					zap.Error(err))
			}
		}()
	}

	h.logger.Info("New company registered",
		zap.String("company", req.CompanyName),
		zap.String("username", req.Username),
		zap.String("slug", slug))

	return envelope.New(http.StatusCreated, "auth.register.success", gin.H{
		"user_id":  newUser.ID,
		"username": newUser.UserName,
		"email":    newUser.Email,
	})
}

// VerifyEmail activates the user's account after clicking the email verification link.
func (h *UserHandler) VerifyEmail(c *gin.Context) envelope.Response {
	token := c.Query("token")
	if token == "" {
		return envelope.ErrorResponse(http.StatusBadRequest, "auth.verify_email.invalid_token", core_errors.ErrAuthInvalidVerificationToken)
	}

	userID, err := auth.ParseEmailVerificationToken(token)
	if err != nil {
		h.logger.Warn("Invalid email verification token", zap.Error(err))
		return envelope.ErrorResponse(http.StatusUnauthorized, "auth.verify_email.invalid_token", core_errors.ErrAuthInvalidVerificationToken)
	}

	now := time.Now()
	if err := h.db.Model(&user_models.User{}).Where("id = ?", userID).Updates(map[string]interface{}{
		"email_verified":    true,
		"email_verified_at": now,
	}).Error; err != nil {
		h.logger.Error("Failed to verify email", zap.Uint("user_id", userID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	h.logger.Info("Email verified", zap.Uint("user_id", userID))
	return envelope.SuccessResponse(nil, "auth.verify_email.success")
}

func (h *UserHandler) ResetPassword(c *gin.Context) envelope.Response {
	var req struct {
		Token       string `json:"token" binding:"required"`
		NewPassword string `json:"new_password" binding:"required,min=10"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrAuthInvalidRequest)
	}

	userID, fingerprint, err := auth.ParsePasswordResetToken(req.Token)
	if err != nil {
		h.logger.Warn("Invalid password reset token", zap.Error(err))
		return envelope.ErrorResponse(http.StatusUnauthorized, "auth.reset_password.invalid_token", core_errors.ErrAuthInvalidPasswordResetToken)
	}

	var user user_models.User
	if err := h.db.First(&user, userID).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrUserNotFound)
	}

	// The link works once: after the password changes it no longer matches.
	if !auth.MatchesPasswordResetToken(fingerprint, user.Password) {
		h.logger.Warn("Password reset token already used or outdated", zap.Uint("user_id", userID))
		return envelope.ErrorResponse(http.StatusUnauthorized, "auth.reset_password.invalid_token", core_errors.ErrAuthInvalidPasswordResetToken)
	}

	hashed, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		h.logger.Error("Failed to hash password", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	if err := storeNewPassword(h.db, user.ID, hashed); err != nil {
		h.logger.Error("Failed to update password", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	if err := RevokeUserSessions(h.db, user.ID); err != nil {
		h.logger.Error("Failed to revoke sessions after password reset", zap.Uint("user_id", userID), zap.Error(err))
	}

	h.alertSecurity(user, eventPasswordChanged, c)
	h.logger.Info("Password reset successfully", zap.Uint("user_id", userID))
	return envelope.SuccessResponse(nil, "auth.reset_password.success")
}

// ChangePassword lets a signed-in user replace their password. It asks for
// the current one so a stolen session can't lock the owner out, and revokes
// every refresh session afterwards (the web app signs out and logs in again).
func (h *UserHandler) ChangePassword(c *gin.Context) envelope.Response {
	var req struct {
		CurrentPassword string `json:"current_password" binding:"required"`
		NewPassword     string `json:"new_password" binding:"required,min=10"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrAuthInvalidRequest)
	}

	userID := c.GetInt64("user_id")
	var user user_models.User
	if err := h.db.First(&user, userID).Error; err != nil {
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrUserNotFound)
	}

	// Same lockout as login: a stolen session can't brute-force the password.
	if err := h.lockout.check(h.db, h.logger, user.ID, func() bool {
		return auth.CompareHashAndPassword(user.Password, req.CurrentPassword)
	}); err != nil {
		switch {
		case errors.Is(err, errAccountLocked):
			h.logger.Warn("Change password refused: account locked", zap.Uint("user_id", user.ID))
			return accountLockedResponse()
		case errors.Is(err, errWrongPassword):
			return envelope.ErrorResponse(http.StatusUnprocessableEntity, "auth.change_password.wrong_current", core_errors.ErrAuthWrongCurrentPassword)
		default:
			h.logger.Error("Change password: failed to check password", zap.Uint("user_id", user.ID), zap.Error(err))
			return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
		}
	}
	if req.NewPassword == req.CurrentPassword {
		return envelope.ErrorResponse(http.StatusBadRequest, "auth.change_password.same_password", core_errors.ErrAuthSamePassword)
	}

	hashed, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		h.logger.Error("Failed to hash password", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}
	if err := storeNewPassword(h.db, user.ID, hashed); err != nil {
		h.logger.Error("Failed to update password", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}
	if err := RevokeUserSessions(h.db, user.ID); err != nil {
		h.logger.Error("Failed to revoke sessions after password change", zap.Uint("user_id", user.ID), zap.Error(err))
	}

	h.alertSecurity(user, eventPasswordChanged, c)
	h.logger.Info("Password changed", zap.Uint("user_id", user.ID))
	return envelope.SuccessResponse(nil, "auth.change_password.success")
}

// storeNewPassword saves an already hashed password and stamps
// password_changed_at, which makes AuthMiddleware reject every access token
// issued before now. The cached user check is dropped so this instance
// applies it on the next request. It also lifts any account lockout (a reset
// proves control of the mailbox, a change proved the current password),
// except for a user with two-factor authentication: neither proves the
// second factor, so the counter of code guesses stays.
func storeNewPassword(db *gorm.DB, userID uint, hashed string) error {
	err := db.Model(&user_models.User{}).Where("id = ?", userID).Updates(map[string]any{
		"password":            hashed,
		"password_changed_at": time.Now(),
	}).Error
	if err == nil {
		err = clearPasswordLockout(db, userID)
	}
	auth_middleware.ForgetUser(userID)
	return err
}

// rehashPassword stores password, just verified for user, again when its hash
// has an outdated bcrypt cost. The password is the same, so password_changed_at
// stays and no session ends. It writes only while the verified hash is still the
// stored one, so it never undoes a concurrent password change. Best-effort: on
// failure the old hash keeps working and the next login retries.
func (h *UserHandler) rehashPassword(user *user_models.User, password string) {
	if !auth.NeedsRehash(user.Password) {
		return
	}
	hashed, err := auth.HashPassword(password)
	if err != nil {
		h.logger.Warn("Failed to rehash password", zap.Uint("user_id", user.ID), zap.Error(err))
		return
	}
	res := h.db.Model(&user_models.User{}).
		Where("id = ? AND password = ?", user.ID, user.Password).
		UpdateColumn("password", hashed)
	if res.Error != nil {
		h.logger.Warn("Failed to store rehashed password", zap.Uint("user_id", user.ID), zap.Error(res.Error))
		return
	}
	if res.RowsAffected == 1 {
		user.Password = hashed
	}
}

// sendPasswordResetEmail is replaced in tests.
var sendPasswordResetEmail = func(toEmail, userName, resetURL string) error {
	return mailer.NewMailer().SendPasswordReset(toEmail, userName, resetURL)
}

// ForgotPassword emails a single-use reset link to the user identified by
// username or email. The answer is the same whether the user exists or not,
// so it can't be used to find out which accounts exist.
func (h *UserHandler) ForgotPassword(c *gin.Context) envelope.Response {
	var req struct {
		Identifier string `json:"identifier" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrAuthInvalidRequest)
	}

	user, err := findUserByLogin(h.db, req.Identifier)
	if err != nil || user.Email == "" {
		h.logger.Info("Password reset requested for unknown user or user without email")
		return envelope.SuccessResponse(nil, "auth.forgot_password.sent")
	}

	token, err := auth.GeneratePasswordResetToken(user.ID, user.Password, auth.PasswordResetTTL)
	if err != nil {
		h.logger.Error("Failed to generate password reset token", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrAuthTokenGenerateError)
	}

	resetURL := fmt.Sprintf("%s/reset-password?token=%s", config.Get().AppURL, token)
	// Sent in the background so the response time doesn't reveal whether
	// the user exists.
	go func() {
		if err := sendPasswordResetEmail(user.Email, user.UserName, resetURL); err != nil {
			h.logger.Error("Failed to send password reset email", zap.Uint("user_id", user.ID), zap.Error(err))
		}
	}()

	h.logger.Info("Password reset email requested", zap.Uint("user_id", user.ID))
	return envelope.SuccessResponse(nil, "auth.forgot_password.sent")
}

// findUserByLogin finds the user someone signs in as: by username, or by
// email when the identifier is one. An email shared by several users
// identifies none of them.
func findUserByLogin(db *gorm.DB, identifier string) (user_models.User, error) {
	identifier = strings.TrimSpace(identifier)
	// A fresh session per query: a chained handle (e.g. Omit) would keep the
	// first Where in the second query.
	db = db.Session(&gorm.Session{})
	var user user_models.User
	if identifier == "" {
		return user, gorm.ErrRecordNotFound
	}
	err := db.Where("user_name = ?", identifier).First(&user).Error
	if err == nil || !errors.Is(err, gorm.ErrRecordNotFound) || !strings.Contains(identifier, "@") {
		return user, err
	}

	var matches []user_models.User
	if err := db.Where("LOWER(email) = LOWER(?)", identifier).Limit(2).Find(&matches).Error; err != nil {
		return user, err
	}
	if len(matches) != 1 {
		return user, gorm.ErrRecordNotFound
	}
	return matches[0], nil
}
