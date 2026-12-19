package lifestyle

import (
	"encoding/json"
	"testing"
)

func TestOptionalStringDistinguishesAbsentNullAndValue(t *testing.T) {
	type body struct {
		Unit optionalString `json:"unit"`
	}

	cases := []struct {
		name      string
		json      string
		wantSet   bool
		wantValue *string
	}{
		{"absent", `{}`, false, nil},
		{"null clears", `{"unit": null}`, true, nil},
		{"value sets", `{"unit": "kg"}`, true, strPtr("kg")},
		{"empty string", `{"unit": ""}`, true, strPtr("")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b body
			if err := json.Unmarshal([]byte(tc.json), &b); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}

			if b.Unit.Set != tc.wantSet {
				t.Fatalf("Set = %v; want %v", b.Unit.Set, tc.wantSet)
			}
			if (b.Unit.Value == nil) != (tc.wantValue == nil) || (b.Unit.Value != nil && *b.Unit.Value != *tc.wantValue) {
				t.Fatalf("Value = %v; want %v", b.Unit.Value, tc.wantValue)
			}
		})
	}
}

func TestOptionalStringRejectsNonString(t *testing.T) {
	var b struct {
		Unit optionalString `json:"unit"`
	}

	if err := json.Unmarshal([]byte(`{"unit": 5}`), &b); err == nil {
		t.Fatal("expected an error for a non-string unit")
	}
}
