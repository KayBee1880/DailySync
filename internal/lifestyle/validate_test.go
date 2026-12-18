package lifestyle

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeName(t *testing.T) {
	valid := []struct{ in, want string }{
		{"Fitness", "Fitness"},
		{"  Sleep  ", "Sleep"},
		{"Language learning", "Language learning"},
		{"Ünïcödé", "Ünïcödé"},
		{strings.Repeat("a", 50), strings.Repeat("a", 50)},
	}
	for _, tc := range valid {
		got, err := normalizeName(tc.in, "name", 50)
		if err != nil || got != tc.want {
			t.Errorf("normalizeName(%q) = %q, %v; want %q, nil", tc.in, got, err, tc.want)
		}
	}

	invalid := []string{
		"",
		"   ",
		strings.Repeat("a", 51),
		"tab\there",
		"line\nbreak",
	}
	for _, in := range invalid {
		_, err := normalizeName(in, "name", 50)
		var verr *ValidationError
		if !errors.As(err, &verr) {
			t.Errorf("normalizeName(%q) err = %v; want *ValidationError", in, err)
		}
	}
}

func TestNormalizeNameCountsRunes(t *testing.T) {
	name := strings.Repeat("é", 50)
	if _, err := normalizeName(name, "name", 50); err != nil {
		t.Fatalf("50 two-byte characters should fit a 50-character limit: %v", err)
	}
}

func TestIsUUID(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"73b4cc63-f1d8-4f28-9be8-17b55a00eb97", true},
		{"73B4CC63-F1D8-4F28-9BE8-17B55A00EB97", true},
		{"", false},
		{"abc", false},
		{"73b4cc63f1d84f289be817b55a00eb97", false},
		{"73b4cc63-f1d8-4f28-9be8-17b55a00eb9g", false},
		{"73b4cc63_f1d8_4f28_9be8_17b55a00eb97", false},
		{"73b4cc63-f1d8-4f28-9be8-17b55a00eb970", false},
	}

	for _, tc := range cases {
		if got := isUUID(tc.in); got != tc.want {
			t.Errorf("isUUID(%q) = %v; want %v", tc.in, got, tc.want)
		}
	}
}
