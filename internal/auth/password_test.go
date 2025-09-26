package auth

import (
	"errors"
	"net/http"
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

func TestGetBearerToken(t *testing.T) {
	testCases := []struct {
		headers   map[string]string
		want      string
		shouldErr bool
	}{
		{
			headers: map[string]string{"Authorization": "Bearer MEOW"},
			want:    "MEOW",
		},
		{
			headers: map[string]string{"Authorization": "Bearer MEOW"},
			want:    "MEOW",
		},
		{
			headers: map[string]string{"Authorization": "Bearer 0xb3page"},
			want:    "0xb3page",
		},
		{
			headers: map[string]string{"Authorization": "Bearer MEOW", "Sender": "Luna"},
			want:    "MEOW",
		},
		{
			headers:   map[string]string{},
			shouldErr: true,
		},
		{
			headers:   map[string]string{"Authorizations": "Bearer MeowMeowMeow"},
			shouldErr: true,
		},
		{
			headers:   map[string]string{"Sender": "Luna"},
			shouldErr: true,
		},
		{
			headers:   map[string]string{"Authorization": "Bearer"},
			shouldErr: true,
		},
		{
			headers:   map[string]string{"Authorization": "Meow"},
			shouldErr: true,
		},
		{
			headers:   map[string]string{"Authorization": "BearerMeow"},
			shouldErr: true,
		},
		{
			headers:   map[string]string{"Authorization": ""},
			shouldErr: true,
		},
	}

	for _, tc := range testCases {
		headers := http.Header{}
		for k, v := range tc.headers {
			headers.Set(k, v)
		}

		bearerToken, err := GetBearerToken(headers)

		switch tc.shouldErr {
		case false:
			if err != nil {
				t.Errorf("unexpected error. want='%v', got err '%v'. headers='%v'",
					tc.want, err, tc.headers)
				continue
			}
			if bearerToken != tc.want {
				t.Errorf("wrong bearer token. want='%v', got='%v'. headers='%v'",
					tc.want, bearerToken, tc.headers)
			}
		case true:
			if err == nil {
				t.Errorf("expected error. headers='%v'",
					tc.headers)
			}
		}
	}
}
