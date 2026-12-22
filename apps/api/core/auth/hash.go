package auth

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// passwordCost is the bcrypt cost of new password hashes. A hash carries its own
// cost, so older ones (cost 14) stay valid; NeedsRehash tells them apart.
const passwordCost = 12

// hashCost is passwordCost, except in a binary built by `go test`: there each
// hash and compare would take about a second, and the auth suites do hundreds.
// testing.Testing() is always false in the API binary.
func hashCost() int {
	if testing.Testing() {
		return bcrypt.MinCost
	}
	return passwordCost
}

func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), hashCost())
	return string(bytes), err
}

func CompareHashAndPassword(hashedPassword string, password string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password))
	return err == nil
}

// NeedsRehash reports whether hashedPassword is a bcrypt hash with a cost other
// than the one HashPassword uses today.
func NeedsRehash(hashedPassword string) bool {
	cost, err := bcrypt.Cost([]byte(hashedPassword))
	return err == nil && cost != hashCost()
}

// MinPasswordLength is the shortest password a clinic user or a backoffice
// admin may set (mirrored by the web and backoffice forms).
const MinPasswordLength = 10
