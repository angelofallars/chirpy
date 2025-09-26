package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func TestHashPassword(t *testing.T) {
	passwords := []string{
		"foo",
		"bar",
		"12345",
		"Hell0W0rld",
		"Frbm2Ivl7hNB9W",
		"6JUG0wtJ5cU7nUuA",
	}

	for i, password := range passwords {
		hash, err := HashPassword(password)
		if err != nil {
			t.Errorf("hashing password '%v' errored: %v",
				password, err)
			continue
		}

		for j, comparePassword := range passwords {
			err := CheckPasswordHash(comparePassword, hash)

			if err != nil && !errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
				t.Errorf("comparing hash of password '%v' to '%v' errored: %v",
					password, comparePassword, err)
			}

			shouldMatch := i == j
			isMatch := err == nil

			switch shouldMatch {
			case true:
				if !isMatch {
					t.Errorf("hash of password '%v' does not match with password",
						password)
				}
			case false:
				if isMatch {
					t.Errorf("hash of password '%v' matches with password '%v'",
						password, comparePassword)
				}
			}
		}
	}
}

func TestJwt(t *testing.T) {
	secrets := []string{
		"foo",
		"bar",
		"12345",
		"Hell0W0rld",
		"Frbm2Ivl7hNB9W",
		"6JUG0wtJ5cU7nUuA",
	}

	for i, secret := range secrets {
		id := uuid.New()
		signedString, err := MakeJWT(id, secret, time.Second*5)
		if err != nil {
			t.Errorf("error making JWT: %v", err)
			continue
		}

		expiredString, err := MakeJWT(id, secret, -time.Second)
		if err != nil {
			t.Errorf("error making expired JWT: %v", err)
			continue
		}

		if _, err := ValidateJWT(expiredString, secret); err == nil {
			t.Errorf("expected expired JWT to err")
			continue
		}

		for j, compareSecret := range secrets {
			validatedID, err := ValidateJWT(signedString, compareSecret)

			shouldMatch := i == j

			if err != nil {
				if shouldMatch {
					t.Errorf("error validating JWT: %v", err)
				}
				continue
			}

			if validatedID.String() != id.String() {
				t.Errorf("invalid validated ID. want='%v', got='%v'", id, validatedID)
			}
		}
	}
}
