package auth

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// passwordCost is the bcrypt cost of every stored password.
const passwordCost = 14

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

// MinPasswordLength is the shortest password a clinic user or a backoffice
// admin may set (mirrored by the web and backoffice forms).
const MinPasswordLength = 10
