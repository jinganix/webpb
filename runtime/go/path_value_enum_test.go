package webpb

import "testing"

type color int32

func (x color) String() string {
	if x == 1 {
		return "RED"
	}
	return ""
}

func TestPathValueEnumRendersNumeric(t *testing.T) {
	if got := PathValue(color(1)); got != "1" {
		t.Fatalf("enum path value must render numeric like TS/Java, got %q", got)
	}
	if got := Query("?", map[string]any{"c": color(1)}); got != "?c=1" {
		t.Fatalf("enum query value must render numeric like TS/Java, got %q", got)
	}
}
