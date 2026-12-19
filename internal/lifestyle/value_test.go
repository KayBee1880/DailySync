package lifestyle

import (
	"errors"
	"testing"
)

func TestParseValue(t *testing.T) {
	cases := []struct {
		kind  MetricKind
		raw   string
		want  string
		valid bool
	}{
		{MetricBoolean, "1", "1.00", true},
		{MetricBoolean, "0", "0.00", true},
		{MetricBoolean, "2", "", false},
		{MetricBoolean, "0.5", "", false},

		{MetricCount, "0", "0.00", true},
		{MetricCount, "8", "8.00", true},
		{MetricCount, "100000", "100000.00", true},
		{MetricCount, "100001", "", false},
		{MetricCount, "2.5", "", false},
		{MetricCount, "-1", "", false},

		{MetricDuration, "45", "45.00", true},
		{MetricDuration, "1440", "1440.00", true},
		{MetricDuration, "1441", "", false},
		{MetricDuration, "30.5", "", false},

		{MetricRating, "1", "1.00", true},
		{MetricRating, "10", "10.00", true},
		{MetricRating, "0", "", false},
		{MetricRating, "11", "", false},
		{MetricRating, "7.5", "", false},

		{MetricQuantity, "2.5", "2.50", true},
		{MetricQuantity, "0.01", "0.01", true},
		{MetricQuantity, "1000000", "1000000.00", true},
		{MetricQuantity, "0", "", false},
		{MetricQuantity, "0.001", "", false},
		{MetricQuantity, "1000000.01", "", false},

		{MetricCount, "", "", false},
		{MetricCount, "1e3", "", false},
		{MetricCount, "1E3", "", false},
		{MetricCount, "123456789012345678901", "", false},
	}

	for _, tc := range cases {
		got, err := parseValue(tc.kind, tc.raw)

		if !tc.valid {
			var verr *ValidationError
			if !errors.As(err, &verr) {
				t.Errorf("parseValue(%s, %q) err = %v; want *ValidationError", tc.kind, tc.raw, err)
			}
			continue
		}

		if err != nil || got != tc.want {
			t.Errorf("parseValue(%s, %q) = %q, %v; want %q, nil", tc.kind, tc.raw, got, err, tc.want)
		}
	}
}

func TestParseValueIsExact(t *testing.T) {
	got, err := parseValue(MetricQuantity, "0.30")
	if err != nil || got != "0.30" {
		t.Fatalf("parseValue(quantity, 0.30) = %q, %v; decimals must not pick up float error", got, err)
	}
}

func TestParseValueUnknownKindIsInternalError(t *testing.T) {
	_, err := parseValue("minutes", "5")

	var verr *ValidationError
	if err == nil || errors.As(err, &verr) {
		t.Fatalf("err = %v; want a non-validation error for an unknown kind", err)
	}
}

func TestFormatValue(t *testing.T) {
	cases := map[string]string{
		"45.00":      "45",
		"2.50":       "2.5",
		"0.01":       "0.01",
		"0.00":       "0",
		"100000.00":  "100000",
		"10":         "10",
		"1000000.10": "1000000.1",
	}

	for in, want := range cases {
		if got := formatValue(in); got != want {
			t.Errorf("formatValue(%q) = %q; want %q", in, got, want)
		}
	}
}
