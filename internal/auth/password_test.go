package auth

import (
	"errors"
	"testing"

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
