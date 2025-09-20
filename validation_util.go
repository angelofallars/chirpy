package main

import (
	"net/mail"
	"slices"
	"strings"
)

func isEmail(email string) bool {
	emailAddress, err := mail.ParseAddress(email)
	return err == nil && emailAddress.Address == email
}

func cleanText(text string) string {
	words := strings.Split(text, " ")

	filteredWords := []string{}

	const profaneReplacement = "****"

	for _, word := range words {
		if slices.Contains(profaneWords, strings.ToLower(word)) {
			filteredWords = append(filteredWords, profaneReplacement)
			continue
		}

		filteredWords = append(filteredWords, word)
	}

	cleanedText := strings.Join(filteredWords, " ")

	return cleanedText
}
