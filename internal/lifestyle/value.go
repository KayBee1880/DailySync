package lifestyle

import (
	"fmt"
	"math/big"
	"strings"
)

const (
	maxValueChars    = 20
	maxCountValue    = 100000
	maxDurationValue = 1440
	maxQuantityValue = 1000000
)

var hundred = big.NewRat(100, 1)

func parseValue(kind MetricKind, raw string) (string, error) {
	if raw == "" {
		return "", &ValidationError{Message: "value is required"}
	}
	if len(raw) > maxValueChars || strings.ContainsAny(raw, "eE") {
		return "", &ValidationError{Message: "value must be a plain decimal number, like 2.5"}
	}

	r, ok := new(big.Rat).SetString(raw)
	if !ok {
		return "", &ValidationError{Message: "value must be a number"}
	}

	switch kind {
	case MetricBoolean:
		if !isWholeInRange(r, 0, 1) {
			return "", &ValidationError{Message: "boolean habits take 1 (done) or 0 (not done)"}
		}
	case MetricCount:
		if !isWholeInRange(r, 0, maxCountValue) {
			return "", &ValidationError{Message: fmt.Sprintf("count habits take a whole number from 0 to %d", maxCountValue)}
		}
	case MetricDuration:
		if !isWholeInRange(r, 0, maxDurationValue) {
			return "", &ValidationError{Message: fmt.Sprintf("duration habits take whole minutes from 0 to %d", maxDurationValue)}
		}
	case MetricRating:
		if !isWholeInRange(r, 1, 10) {
			return "", &ValidationError{Message: "rating habits take a whole number from 1 to 10"}
		}
	case MetricQuantity:
		if r.Sign() <= 0 || r.Cmp(big.NewRat(maxQuantityValue, 1)) > 0 || !new(big.Rat).Mul(r, hundred).IsInt() {
			return "", &ValidationError{Message: fmt.Sprintf("quantity habits take a number greater than 0 and up to %d, with at most 2 decimal places", maxQuantityValue)}
		}
	default:
		return "", fmt.Errorf("lifestyle: unknown metric kind %q", kind)
	}

	return r.FloatString(2), nil
}

func isWholeInRange(r *big.Rat, min, max int64) bool {
	return r.IsInt() && r.Cmp(big.NewRat(min, 1)) >= 0 && r.Cmp(big.NewRat(max, 1)) <= 0
}

func formatValue(stored string) string {
	if !strings.Contains(stored, ".") {
		return stored
	}

	trimmed := strings.TrimRight(stored, "0")
	return strings.TrimSuffix(trimmed, ".")
}
