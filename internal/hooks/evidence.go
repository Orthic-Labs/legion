package hooks

import "strings"

var evidenceMarkers = []string{
	"```",
	"](",
	"not verified",
	"http://",
	"https://",
	"test result",
	" passed",
	" tests pass",
	"exit code",
}

func MessageCitesEvidence(message string) bool {
	if citesCommitHash(message) {
		return true
	}
	lowered := strings.ToLower(strings.ReplaceAll(message, "İ", "i̇"))
	for _, marker := range evidenceMarkers {
		if strings.Contains(lowered, marker) {
			return true
		}
	}
	for _, raw := range strings.Fields(message) {
		if tokenCitesLocation(strings.Trim(raw, "`(),.;\"'[]")) {
			return true
		}
	}
	return false
}

func citesCommitHash(message string) bool {
	parts := strings.Split(message, "`")
	for i := 1; i < len(parts); i += 2 {
		if isCommitHash(parts[i]) {
			return true
		}
	}
	return false
}

func isCommitHash(span string) bool {
	if len(span) < 7 || len(span) > 40 {
		return false
	}
	hasDigit := false
	for i := 0; i < len(span); i++ {
		c := span[i]
		switch {
		case '0' <= c && c <= '9':
			hasDigit = true
		case ('a' <= c && c <= 'f') || ('A' <= c && c <= 'F'):
		default:
			return false
		}
	}
	return hasDigit
}

func tokenCitesLocation(token string) bool {
	pieces := strings.Split(token, ":")
	for i := 0; i+1 < len(pieces); i++ {
		if isASCIIDigits(pieces[i+1]) && (strings.Contains(pieces[i], ".") || strings.Contains(pieces[i], "/")) {
			return true
		}
	}
	return false
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
