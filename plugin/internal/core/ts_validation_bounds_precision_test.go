package core_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/core"
)

// The framework-neutral TS validation object is typed min/max as
// number | string. Emitting a JS number for a uint64 bound loses the
// low digits, and two adjacent bounds can collapse to the same number,
// so exact values must survive as string literals.
func TestTsValidationRulePreservesUnrepresentableIntegerBounds(t *testing.T) {
	rule := &core.TsFieldValidationRule{
		HasMin: true, Min: "18446744073709551614",
		HasMax: true, Max: "18446744073709551615",
	}
	got := core.FormatTsValidationRule(rule)
	if !strings.Contains(got, `min: "18446744073709551614"`) ||
		!strings.Contains(got, `max: "18446744073709551615"`) {
		t.Fatalf("huge integer bounds must stay exact strings, got %s", got)
	}
}

// A decimal that rounds when parsed as a double must keep its descriptor
// text too; otherwise min and max at adjacent long decimals render equal.
func TestTsValidationRulePreservesRoundedDecimalBounds(t *testing.T) {
	rule := &core.TsFieldValidationRule{
		HasMin: true, Min: "0.10000000000000000001",
		HasMax: true, Max: "0.10000000000000000002",
	}
	got := core.FormatTsValidationRule(rule)
	if !strings.Contains(got, `min: "0.10000000000000000001"`) ||
		!strings.Contains(got, `max: "0.10000000000000000002"`) {
		t.Fatalf("long decimal bounds must stay exact strings, got %s", got)
	}
}

// Ordinary bounds keep their existing numeric rendering.
func TestTsValidationRuleKeepsSmallBoundsNumeric(t *testing.T) {
	rule := &core.TsFieldValidationRule{
		HasMin: true, Min: "010",
		HasMax: true, Max: "01e3",
	}
	got := core.FormatTsValidationRule(rule)
	if !strings.Contains(got, "min: 10") || !strings.Contains(got, "max: 1000") {
		t.Fatalf("ordinary bounds must stay numbers, got %s", got)
	}
}
