package lifestyle

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

func normalizeName(raw, field string, maxRunes int) (string, error) {
	name := strings.TrimSpace(raw)

	n := utf8.RuneCountInString(name)
	if n == 0 {
		return "", &ValidationError{Message: field + " is required"}
	}
	if n > maxRunes {
		return "", &ValidationError{Message: fmt.Sprintf("%s must be at most %d characters", field, maxRunes)}
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", &ValidationError{Message: field + " must not contain control characters"}
	}

	return name, nil
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}

	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !isHexDigit(c) {
				return false
			}
		}
	}

	return true
}

func isHexDigit(c byte) bool {
	return ('0' <= c && c <= '9') || ('a' <= c && c <= 'f') || ('A' <= c && c <= 'F')
}
