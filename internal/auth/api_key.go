package auth

import (
	"errors"
	"net/http"
	"strings"
)

func GetAPIKey(headers http.Header) (string, error) {
	authorization := headers.Get("Authorization")
	if authorization == "" {
		return "", errors.New("could not find 'Authorization' header")
	}

	words := strings.Split(authorization, " ")
	if len(words) != 2 || words[0] != "ApiKey" {
		return "", errors.New("malformed 'Authorization' header value")
	}

	return words[1], nil
}
