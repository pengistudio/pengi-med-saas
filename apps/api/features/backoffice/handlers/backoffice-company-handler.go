package backoffice_handlers

import (
	"fmt"
	"net/http"
	"pengi-med-saas/core/auth"
	"pengi-med-saas/core/config"
	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"
	"pengi-med-saas/core/tenantdb"
	clinical_services "pengi-med-saas/features/clinical/services"
	company_models "pengi-med-saas/features/companies/models"
	tenant_models "pengi-med-saas/features/tenants/models"
	user_handlers "pengi-med-saas/features/users/handlers"
	auth_middleware "pengi-med-saas/features/users/middleware"
	user_models "pengi-med-saas/features/users/models"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type BackofficeCompanyHandler struct {
	db     *gorm.DB
	logger *zap.Logger
}

func NewBackofficeCompanyHandler(db *gorm.DB, logger *zap.Logger) *BackofficeCompanyHandler {
	return &BackofficeCompanyHandler{
		db:     tenantdb.System(db),
		logger: logger,
	}
}

// ── Request / Response DTOs ─────────────────────────────────────────────────

type CreateCompanyRequest struct {
	LegalName string `json:"legal_name" binding:"required"`
	TradeName string `json:"trade_name" binding:"required"`
	PlanCode  string `json:"plan_code"`
}

type UpdateCompanyRequest struct {
	LegalName string `json:"legal_name"`
	TradeName string `json:"trade_name"`
	PlanCode  string `json:"plan_code"`
}

// ── Helpers ─────────────────────────────────────────────────────────────────

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "-")
	// remove non-alphanumeric chars except hyphens
	var b strings.Builder
	for _, c := range s {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// ── Handlers ────────────────────────────────────────────────────────────────

func (h *BackofficeCompanyHandler) GetCompanies(c *gin.Context) envelope.Response {
	var companies []company_models.Company
	if err := h.db.Preload("Tenant").Preload("Subscriptions", "status = ? AND expires_at > NOW()", "active").Find(&companies).Error; err != nil {
		h.logger.Error("Failed to fetch companies", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	h.logger.Info("Companies fetched successfully", zap.Int("count", len(companies)))
	return envelope.SuccessResponse(companies, "backoffice.company.list.success")
}

func (h *BackofficeCompanyHandler) GetCompanyByID(c *gin.Context) envelope.Response {
	id := c.Param("id")

	var company company_models.Company
	if err := h.db.Preload("Tenant").First(&company, id).Error; err != nil {
		h.logger.Error("Company not found", zap.String("id", id), zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "company.not_found", core_errors.ErrCompanyNotFound)
	}

	return envelope.SuccessResponse(company, "backoffice.company.found")
}

func (h *BackofficeCompanyHandler) CreateCompany(c *gin.Context) envelope.Response {
	var req CreateCompanyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.logger.Error("Invalid request body", zap.Error(err))
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrBackofficeInvalidRequest)
	}

	var company company_models.Company

	err := h.db.Transaction(func(tx *gorm.DB) error {
		// 1. Create Tenant — DisplayToken is required (uniqueIndex)
		tenant := tenant_models.Tenant{
			Name:         req.TradeName,
			Slug:         slugify(req.TradeName),
			DisplayToken: tenant_models.NewDisplayToken(),
		}
		if err := tx.Create(&tenant).Error; err != nil {
			return fmt.Errorf("failed to create tenant: %w", err)
		}
		if err := clinical_services.SeedExamCatalog(tx, tenant.ID); err != nil {
			return fmt.Errorf("failed to seed exam catalog: %w", err)
		}

		// 2. Create Company
		company = company_models.Company{
			LegalName: req.LegalName,
			TradeName: req.TradeName,
			PlanCode:  req.PlanCode,
			TenantID:  tenant.ID,
		}
		if err := tx.Create(&company).Error; err != nil {
			return fmt.Errorf("failed to create company: %w", err)
		}

		return nil
	})

	if err != nil {
		h.logger.Error("Failed to create company", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	// Reload with Tenant
	h.db.Preload("Tenant").First(&company, company.ID)

	h.logger.Info("Company created successfully", zap.String("trade_name", req.TradeName))
	return envelope.New(http.StatusCreated, "backoffice.company.create.success", company)
}

func (h *BackofficeCompanyHandler) UpdateCompany(c *gin.Context) envelope.Response {
	id := c.Param("id")

	var company company_models.Company
	if err := h.db.First(&company, id).Error; err != nil {
		h.logger.Error("Company not found for update", zap.String("id", id), zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "company.not_found", core_errors.ErrCompanyNotFound)
	}

	var req UpdateCompanyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrBackofficeInvalidRequest)
	}

	updates := map[string]interface{}{}
	if req.LegalName != "" {
		updates["legal_name"] = req.LegalName
	}
	if req.TradeName != "" {
		updates["trade_name"] = req.TradeName
	}
	if req.PlanCode != "" {
		updates["plan_code"] = req.PlanCode
	}

	if err := h.db.Model(&company).Updates(updates).Error; err != nil {
		h.logger.Error("Failed to update company", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	h.db.Preload("Tenant").First(&company, company.ID)

	h.logger.Info("Company updated successfully", zap.String("id", id))
	return envelope.SuccessResponse(company, "backoffice.company.update.success")
}

func (h *BackofficeCompanyHandler) DeleteCompany(c *gin.Context) envelope.Response {
	id := c.Param("id")

	var company company_models.Company
	if err := h.db.First(&company, id).Error; err != nil {
		h.logger.Error("Company not found for deletion", zap.String("id", id), zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "company.not_found", core_errors.ErrCompanyNotFound)
	}

	if err := h.db.Delete(&company).Error; err != nil {
		h.logger.Error("Failed to delete company", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	h.logger.Info("Company deleted successfully", zap.String("id", id))
	return envelope.SuccessResponse(nil, "backoffice.company.delete.success")
}

func (h *BackofficeCompanyHandler) GenerateCompanySignupToken(c *gin.Context) envelope.Response {
	id := c.Param("id")

	var company company_models.Company
	if err := h.db.First(&company, id).Error; err != nil {
		h.logger.Error("Company not found for signup token", zap.String("id", id), zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "company.not_found", core_errors.ErrCompanyNotFound)
	}

	token, err := auth.GenerateCompanySignupToken(company.ID, 0)
	if err != nil {
		h.logger.Error("Failed to generate company signup token", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrAuthTokenGenerateError)
	}

	h.logger.Info("Company signup token generated", zap.String("company_id", id))
	return envelope.SuccessResponse(gin.H{
		"token":      token,
		"company_id": company.ID,
		"trade_name": company.TradeName,
	}, "backoffice.company.signup_token.success")
}

// GenerateCompanyRegisterToken issues a token that lets a prospect register a
// brand-new company through the public /register page.
func (h *BackofficeCompanyHandler) GenerateCompanyRegisterToken(c *gin.Context) envelope.Response {
	token, err := auth.GenerateCompanyRegisterToken()
	if err != nil {
		h.logger.Error("Failed to generate company register token", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrAuthTokenGenerateError)
	}

	h.logger.Info("Company register token generated")
	return envelope.SuccessResponse(gin.H{"token": token}, "backoffice.company.register_token.success")
}

// GetCompanyUsers returns all users linked to a company via Environment records.
func (h *BackofficeCompanyHandler) GetCompanyUsers(c *gin.Context) envelope.Response {
	id := c.Param("id")

	var environments []user_models.Environment
	if err := h.db.
		Where("company_id = ?", id).
		Preload("Role").
		Find(&environments).Error; err != nil {
		h.logger.Error("Failed to fetch company users", zap.String("company_id", id), zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	// Collect user IDs to fetch user details
	userIDs := make([]uint, len(environments))
	for i, env := range environments {
		userIDs[i] = env.UserID
	}

	var users []user_models.User
	if len(userIDs) > 0 {
		if err := h.db.Where("id IN ?", userIDs).Find(&users).Error; err != nil {
			h.logger.Error("Failed to fetch users for company", zap.Error(err))
			return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
		}
	}

	// Build a user map for quick lookup
	userMap := make(map[uint]user_models.User)
	for _, u := range users {
		userMap[u.ID] = u
	}

	// Build the response combining environment + user data
	type CompanyUserResponse struct {
		EnvironmentID     uint   `json:"environment_id"`
		UserID            uint   `json:"user_id"`
		UserName          string `json:"user_name"`
		Email             string `json:"email"`
		RoleID            uint   `json:"role_id"`
		RoleName          string `json:"role_name"`
		EnvironmentName   string `json:"environment_name"`
		MaxOwnedCompanies int    `json:"max_owned_companies"`
		OwnedCompanies    int64  `json:"owned_companies"`
		Locked            bool   `json:"locked"`
		TwoFactorEnabled  bool   `json:"two_factor_enabled"`
	}

	now := time.Now()
	result := make([]CompanyUserResponse, 0, len(environments))
	for _, env := range environments {
		u := userMap[env.UserID]
		var ownedCompanies int64
		h.db.Model(&company_models.Company{}).Where("owner_user_id = ?", env.UserID).Count(&ownedCompanies)
		result = append(result, CompanyUserResponse{
			EnvironmentID:     env.ID,
			UserID:            env.UserID,
			UserName:          u.UserName,
			Email:             u.Email,
			RoleID:            env.RoleID,
			RoleName:          env.Role.Role,
			EnvironmentName:   env.Name,
			MaxOwnedCompanies: u.MaxOwnedCompanies,
			OwnedCompanies:    ownedCompanies,
			Locked:            u.LockedUntil != nil && u.LockedUntil.After(now),
			TwoFactorEnabled:  u.TwoFactorEnabled,
		})
	}

	h.logger.Info("Company users fetched", zap.String("company_id", id), zap.Int("count", len(result)))
	return envelope.SuccessResponse(result, "backoffice.company.users.list.success")
}

// UpdateCompanyUser updates a user's attributes and/or their role within a company.
func (h *BackofficeCompanyHandler) UpdateCompanyUser(c *gin.Context) envelope.Response {
	companyID := c.Param("id")
	userID := c.Param("user_id")

	type UpdateCompanyUserRequest struct {
		UserName          string `json:"user_name"`
		Email             string `json:"email"`
		RoleID            *uint  `json:"role_id"`
		MaxOwnedCompanies *int   `json:"max_owned_companies"`
	}

	var req UpdateCompanyUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		return envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrBackofficeInvalidRequest)
	}

	// Find the environment linking this user to this company
	var env user_models.Environment
	if err := h.db.Where("company_id = ? AND user_id = ?", companyID, userID).First(&env).Error; err != nil {
		h.logger.Error("Environment not found", zap.String("company_id", companyID), zap.String("user_id", userID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrUserNotFound)
	}

	txErr := h.db.Transaction(func(tx *gorm.DB) error {
		// Update user attributes if provided
		userUpdates := map[string]interface{}{}
		if req.UserName != "" {
			userUpdates["user_name"] = req.UserName
		}
		if req.Email != "" {
			userUpdates["email"] = req.Email
		}
		if req.MaxOwnedCompanies != nil {
			userUpdates["max_owned_companies"] = *req.MaxOwnedCompanies
		}
		if len(userUpdates) > 0 {
			if err := tx.Model(&user_models.User{}).Where("id = ?", userID).Updates(userUpdates).Error; err != nil {
				return fmt.Errorf("failed to update user: %w", err)
			}
		}

		// Update role if provided
		if req.RoleID != nil {
			if err := tx.Model(&env).Update("role_id", *req.RoleID).Error; err != nil {
				return fmt.Errorf("failed to update role: %w", err)
			}
		}

		return nil
	})

	if txErr != nil {
		h.logger.Error("Failed to update company user", zap.Error(txErr))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	h.logger.Info("Company user updated", zap.String("company_id", companyID), zap.String("user_id", userID))
	return envelope.SuccessResponse(nil, "backoffice.company.users.update.success")
}

// UnlockCompanyUser clears the failed-login counter and the lockout of a user
// of the company, so they can sign in again before the lock expires.
func (h *BackofficeCompanyHandler) UnlockCompanyUser(c *gin.Context) envelope.Response {
	companyID := c.Param("id")
	userID := c.Param("user_id")

	// The user must belong to this company.
	var env user_models.Environment
	if err := h.db.Where("company_id = ? AND user_id = ?", companyID, userID).First(&env).Error; err != nil {
		h.logger.Error("User not found in company", zap.String("company_id", companyID), zap.String("user_id", userID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrUserNotFound)
	}

	// A map so the zero value and NULL are written.
	if err := h.db.Model(&user_models.User{}).Where("id = ?", env.UserID).Updates(map[string]interface{}{
		"failed_login_attempts": 0,
		"locked_until":          nil,
	}).Error; err != nil {
		h.logger.Error("Failed to unlock company user", zap.String("company_id", companyID), zap.String("user_id", userID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	h.logger.Info("Company user unlocked", zap.String("company_id", companyID), zap.String("user_id", userID))
	return envelope.SuccessResponse(nil, "backoffice.company.users.unlock.success")
}

// ResetCompanyUserTwoFactor turns off two-factor authentication of a user of
// the company (lost authenticator and recovery codes): secret and recovery
// codes deleted, lockout lifted, every session of the user ended.
func (h *BackofficeCompanyHandler) ResetCompanyUserTwoFactor(c *gin.Context) envelope.Response {
	companyID := c.Param("id")
	userID := c.Param("user_id")

	// The user must belong to this company.
	var env user_models.Environment
	if err := h.db.Where("company_id = ? AND user_id = ?", companyID, userID).First(&env).Error; err != nil {
		h.logger.Error("User not found in company", zap.String("company_id", companyID), zap.String("user_id", userID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrUserNotFound)
	}

	if err := user_handlers.ResetTwoFactor(h.db, env.UserID); err != nil {
		h.logger.Error("Failed to reset 2FA of company user", zap.String("company_id", companyID), zap.String("user_id", userID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	h.logger.Info("Company user 2FA reset", zap.String("company_id", companyID), zap.String("user_id", userID))
	return envelope.SuccessResponse(nil, "backoffice.company.users.two_factor_reset.success")
}

// ResetCompanyUserPasskeys removes every passkey of a user of the company
// (lost device) and ends all their sessions.
func (h *BackofficeCompanyHandler) ResetCompanyUserPasskeys(c *gin.Context) envelope.Response {
	companyID := c.Param("id")
	userID := c.Param("user_id")

	// The user must belong to this company.
	var env user_models.Environment
	if err := h.db.Where("company_id = ? AND user_id = ?", companyID, userID).First(&env).Error; err != nil {
		h.logger.Error("User not found in company", zap.String("company_id", companyID), zap.String("user_id", userID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrUserNotFound)
	}

	if err := user_handlers.ResetPasskeys(h.db, env.UserID); err != nil {
		h.logger.Error("Failed to reset passkeys of company user", zap.String("company_id", companyID), zap.String("user_id", userID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}

	h.logger.Info("Company user passkeys reset", zap.String("company_id", companyID), zap.String("user_id", userID))
	return envelope.SuccessResponse(nil, "backoffice.company.users.passkeys_reset.success")
}

// GenerateUserPasswordResetLink generates a password-reset link for a tenant user.
// Returns the link so the backoffice operator can copy and send it manually (or via email later).
func (h *BackofficeCompanyHandler) GenerateUserPasswordResetLink(c *gin.Context) envelope.Response {
	userID := c.Param("user_id")

	var user user_models.User
	if err := h.db.First(&user, userID).Error; err != nil {
		h.logger.Error("User not found for password reset", zap.String("user_id", userID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrUserNotFound)
	}

	token, err := auth.GeneratePasswordResetToken(user.ID, user.Password, auth.PasswordResetBackofficeTTL)
	if err != nil {
		h.logger.Error("Failed to generate password reset token", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrAuthTokenGenerateError)
	}

	appURL := config.Get().AppURL
	link := fmt.Sprintf("%s/reset-password?token=%s", appURL, token)

	h.logger.Info("Password reset link generated", zap.String("user_id", userID))
	return envelope.SuccessResponse(gin.H{
		"link":     link,
		"user_id":  user.ID,
		"username": user.UserName,
		"email":    user.Email,
	}, "backoffice.user.password_reset_link.success")
}

// GetRoles returns all available roles.
func (h *BackofficeCompanyHandler) GetRoles(c *gin.Context) envelope.Response {
	var roles []user_models.Role
	if err := h.db.Find(&roles).Error; err != nil {
		h.logger.Error("Failed to fetch roles", zap.Error(err))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}
	return envelope.SuccessResponse(roles, "backoffice.roles.list.success")
}

// DeleteCompanyUser removes a tenant user and all their environments from the system.
func (h *BackofficeCompanyHandler) DeleteCompanyUser(c *gin.Context) envelope.Response {
	companyID := c.Param("id")
	userID := c.Param("user_id")

	// Verify the user belongs to this company
	var env user_models.Environment
	if err := h.db.Where("company_id = ? AND user_id = ?", companyID, userID).First(&env).Error; err != nil {
		h.logger.Error("User not found in company", zap.String("company_id", companyID), zap.String("user_id", userID), zap.Error(err))
		return envelope.ErrorResponse(http.StatusNotFound, "error.not_found", core_errors.ErrUserNotFound)
	}

	txErr := h.db.Transaction(func(tx *gorm.DB) error {
		// Delete all environments for this user
		if err := tx.Where("user_id = ?", userID).Delete(&user_models.Environment{}).Error; err != nil {
			return err
		}
		// End their sessions: no refresh token of a deleted user works again.
		if err := user_handlers.RevokeUserSessions(tx, env.UserID); err != nil {
			return err
		}
		// Delete the user
		if err := tx.Delete(&user_models.User{}, env.UserID).Error; err != nil {
			return err
		}
		return nil
	})

	if txErr != nil {
		h.logger.Error("Failed to delete company user", zap.Error(txErr))
		return envelope.ErrorResponse(http.StatusInternalServerError, "error.internal", core_errors.ErrInternal)
	}
	// Their access tokens stop at once on this instance (AuthMiddleware).
	auth_middleware.ForgetUser(env.UserID)

	h.logger.Info("Company user deleted", zap.String("user_id", userID), zap.String("company_id", companyID))
	return envelope.SuccessResponse(nil, "backoffice.company.user.delete.success")
}
