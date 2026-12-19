package auth

import (
	_ "embed"
	"strings"
)

// The first 3000 entries are embedded so password checks do not depend on a
// network service or disclose the candidate password to a third party.
//
//go:embed data/common_passwords.txt
var commonPasswordsText string

var commonPasswords = func() map[string]struct{} {
	set := make(map[string]struct{}, 3000)
	for _, value := range strings.Split(commonPasswordsText, "\n") {
		value = strings.TrimSuffix(value, "\r")
		if value != "" {
			set[value] = struct{}{}
		}
	}
	return set
}()

func isCommonPassword(password string) bool {
	_, exists := commonPasswords[password]
	return exists
}
