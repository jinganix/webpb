package webpb_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/runtime/go"
)

type inner struct {
	Note   string `webpb:"note"`
	hidden string
}

func TestPathFieldUnexported(t *testing.T) {
	if got := webpb.PathField(inner{Note: "x", hidden: "y"}, "hidden"); got != "" {
		t.Fatalf("PathField on unexported field = %q, want empty (no panic)", got)
	}
	if got := webpb.PathField(inner{Note: "x"}, "Note"); got != "x" {
		t.Fatalf("PathField exported = %q, want x", got)
	}
}

func TestGetterTypedMap(t *testing.T) {
	if got := webpb.Getter(map[string]string{"a": "b"}, "a"); got != "b" {
		t.Fatalf("Getter(map[string]string) = %v, want b", got)
	}
	if got := webpb.Getter(map[string]int{"a": 3}, "a"); got != 3 {
		t.Fatalf("Getter(map[string]int) = %v, want 3", got)
	}
	if got := webpb.Getter(map[string]map[string]int{"a": {"b": 7}}, "a.b"); got != 7 {
		t.Fatalf("Getter nested typed maps = %v, want 7", got)
	}
}
