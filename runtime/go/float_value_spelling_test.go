package webpb_test

import (
	"math"
	"testing"

	"github.com/jinganix/webpb/runtime/go"
)

// Path/query float spellings must match TS String(number): plain decimal
// for ordinary magnitudes (1e20, 1e15, 123456789.12345679), exponential
// only outside (-6, 21], and no zero-padded exponents (1e-7, not 1e-07).
func TestGoFloatValueSpellingMatchesJs(t *testing.T) {
	cases := []struct {
		value    any
		expected string
	}{
		{float64(1e20), "100000000000000000000"},
		{float64(1e21), "1e%2B21"},
		{float64(1e15), "1000000000000000"},
		{float64(123456789.12345679), "123456789.12345679"},
		{float64(1e-6), "0.000001"},
		{float64(1e-7), "1e-7"},
		{float64(1.5e-7), "1.5e-7"},
		{float64(0.1), "0.1"},
		{float64(2), "2"},
		{float64(-0.0), "0"},
		{float64(math.Inf(1)), "Infinity"},
		{float64(math.Inf(-1)), "-Infinity"},
		{float64(math.NaN()), "NaN"},
		{float32(1e20), "100000000000000000000"},
		{float32(0.1), "0.1"},
	}
	for _, tc := range cases {
		if got := webpb.PathValue(tc.value); got != tc.expected {
			t.Errorf("PathValue(%v) = %q, want %q", tc.value, got, tc.expected)
		}
		// Query values are percent-encoded the same way; the expected
		// form is already the encoded spelling.
		wantQuery := "?v=" + tc.expected
		if got := webpb.Query("?", map[string]any{"v": tc.value}); got != wantQuery {
			t.Errorf("Query(%v) = %q, want %q", tc.value, got, wantQuery)
		}
	}
}
