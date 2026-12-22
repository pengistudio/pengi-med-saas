package user_handlers

import (
	"net/http"
	"testing"

	"pengi-med-saas/core/auth"
	user_models "pengi-med-saas/features/users/models"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// useOldHash stores password with a cost HashPassword doesn't use (tests hash
// with bcrypt.MinCost) and returns the hash.
func useOldHash(t *testing.T, db *gorm.DB, userID uint, password string) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost+1)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&user_models.User{}).Where("id = ?", userID).UpdateColumn("password", string(hash)).Error; err != nil {
		t.Fatal(err)
	}
	return string(hash)
}

func reloadUser(t *testing.T, db *gorm.DB, userID uint) user_models.User {
	t.Helper()
	var u user_models.User
	if err := db.First(&u, userID).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

func TestLogin_RehashesOutdatedHash(t *testing.T) {
	db, h := setupTwoFactor(t)
	user := createResetUser(t, db, "dra.lopez", "lopez@example.com", "password123")
	old := useOldHash(t, db, user.ID, "password123")

	if resp := login(t, h, "dra.lopez", "wrong"); resp.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password: expected 401, got %d", resp.Code)
	}
	if got := reloadUser(t, db, user.ID); got.Password != old {
		t.Fatal("a wrong password changed the stored hash")
	}

	if resp := login(t, h, "dra.lopez", "password123"); resp.Code != http.StatusOK {
		t.Fatalf("login with the old hash: expected 200, got %d", resp.Code)
	}
	got := reloadUser(t, db, user.ID)
	if got.Password == old || auth.NeedsRehash(got.Password) || !auth.CompareHashAndPassword(got.Password, "password123") {
		t.Fatal("expected the same password under a current hash")
	}
	if got.PasswordChangedAt != nil {
		t.Fatal("a rehash must not stamp password_changed_at: it would end the user's sessions")
	}

	if resp := login(t, h, "dra.lopez", "password123"); resp.Code != http.StatusOK {
		t.Fatalf("login with the new hash: expected 200, got %d", resp.Code)
	}
	if again := reloadUser(t, db, user.ID); again.Password != got.Password {
		t.Fatal("a current hash was replaced again")
	}
}

// The MFA token is bound to the stored hash, so the rehash has to come first.
func TestLogin_RehashKeepsTwoFactorChallengeValid(t *testing.T) {
	db, h := setupTwoFactor(t)
	user := createResetUser(t, db, "dra.lopez", "lopez@example.com", "password123")
	secret, _ := enableTwoFactor(t, db, user)
	useOldHash(t, db, user.ID, "password123")

	token := mfaTokenFor(t, h, "dra.lopez", "password123")
	if auth.NeedsRehash(reloadUser(t, db, user.ID).Password) {
		t.Fatal("expected the hash to be updated at the password step")
	}
	if resp, cookies := login2FA(t, h, token, totpAt(t, secret, tfNow)); resp.Code != http.StatusOK || !hasRefreshCookie(cookies) {
		t.Fatalf("second factor after a rehash: got %d %q", resp.Code, resp.Message)
	}
}

func TestRehashPassword_KeepsConcurrentPasswordChange(t *testing.T) {
	db, h := setupTwoFactor(t)
	user := createResetUser(t, db, "dra.lopez", "lopez@example.com", "password123")
	old := useOldHash(t, db, user.ID, "password123")
	verified := reloadUser(t, db, user.ID)

	changed, err := auth.HashPassword("new-password-123")
	if err != nil {
		t.Fatal(err)
	}
	if err := storeNewPassword(db, user.ID, changed); err != nil {
		t.Fatal(err)
	}

	h.rehashPassword(&verified, "password123")
	if got := reloadUser(t, db, user.ID); got.Password != changed {
		t.Fatal("the rehash overwrote a newer password")
	}
	if verified.Password != old {
		t.Fatal("the in-memory user must keep the hash that was verified")
	}
}
