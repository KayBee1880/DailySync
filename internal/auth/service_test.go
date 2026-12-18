package auth

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	valid := map[string]string{
		"bob@example.com":       "bob@example.com",
		"  Bob@Example.COM  ":   "bob@example.com",
		"first.last@sub.ex.org": "first.last@sub.ex.org",
	}
	for in, want := range valid {
		got, err := normalizeEmail(in)
		if err != nil || got != want {
			t.Errorf("normalizeEmail(%q) = %q, %v; want %q, nil", in, got, err, want)
		}
	}

	invalid := []string{
		"",
		"   ",
		"not-an-email",
		"Bob <bob@example.com>",
		"<bob@example.com>",
		strings.Repeat("a", 250) + "@example.com",
	}
	for _, in := range invalid {
		_, err := normalizeEmail(in)
		var verr *ValidationError
		if !errors.As(err, &verr) {
			t.Errorf("normalizeEmail(%q) err = %v; want *ValidationError", in, err)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	cases := []struct {
		name     string
		password string
		wantErr  bool
	}{
		{"too short", "1234567", true},
		{"minimum length", "12345678", false},
		{"multibyte counts runes not bytes", "пароль12", false},
		{"maximum length", strings.Repeat("a", 128), false},
		{"too long", strings.Repeat("a", 129), true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validatePassword(tc.password)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validatePassword(%q) err = %v; wantErr %v", tc.password, err, tc.wantErr)
			}
		})
	}
}
