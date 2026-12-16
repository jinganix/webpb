package webpb

import "testing"

// Getter must walk the same map shapes Populate accepts: CBOR decoders
// produce map[any]any, and the previous map[string]any-only fallback
// returned nil for every nested any-key lookup.
func TestGetterAnyKeyMap(t *testing.T) {
	data := map[any]any{"a": map[any]any{"b": 42}}
	if got := Getter(data, "a.b"); got != 42 {
		t.Fatalf("Getter on map[any]any = %v, want 42", got)
	}
	mixed := map[string]any{"a": map[any]any{"b": 7}}
	if got := Getter(mixed, "a.b"); got != 7 {
		t.Fatalf("Getter on mixed maps = %v, want 7", got)
	}
	sliced := map[string]any{"a": []any{map[any]any{"b": 3}}}
	if got := Getter(sliced, "a.0.b"); got != 3 {
		t.Fatalf("Getter through slice of any-key maps = %v, want 3", got)
	}
	if got := Getter(data, "a.missing"); got != nil {
		t.Fatalf("Getter missing any-key = %v, want nil", got)
	}
	// PathField traversal shares the limitation.
	field := PathField(data, "a.b")
	if field != "42" {
		t.Fatalf("PathField on map[any]any = %q, want %q", field, "42")
	}
}
