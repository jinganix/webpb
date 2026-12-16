package webpb_test

import (
	"testing"

	"github.com/jinganix/webpb/runtime/go"
)

// A generic-map value that is a pointer to "" must count as empty and
// emit the bare key, like map[string]string{""} and TS {a: ""}. It used
// to render "a," because sprintValue derefed the pointer and the caller
// joined the empty string with the comma.
func TestQueryMapPointerToEmptyStringEmitsBareKey(t *testing.T) {
	empty := ""
	x := "x"
	got := webpb.Query("?", map[string]any{
		"q": map[string]*string{"a": &empty, "b": &x, "c": nil},
	})
	if want := "?q=a&q=b%2Cx&q=c"; got != want {
		t.Fatalf("Query = %q, want %q", got, want)
	}
	got = webpb.Query("?", map[string]any{
		"q": map[string]any{"a": &empty},
	})
	if want := "?q=a"; got != want {
		t.Fatalf("Query any-map = %q, want %q", got, want)
	}
	// Nested slices flatten with commas like TS String(array) instead of
	// Go's fmt "[1 2]" spelling; bytes rows join their byte values.
	got = webpb.Query("?", map[string]any{
		"q": [][]byte{{1, 2}, {3}},
	})
	if want := "?q=1%2C2&q=3"; got != want {
		t.Fatalf("Query nested bytes = %q, want %q", got, want)
	}
	got = webpb.Query("?", map[string]any{
		"q": [][]string{{"a", "b"}, {"c"}},
	})
	if want := "?q=a%2Cb&q=c"; got != want {
		t.Fatalf("Query nested slices = %q, want %q", got, want)
	}
	if got := webpb.PathValue([][]int{{1, 2}, {3}}); got != "1%2C2%2C3" {
		t.Fatalf("PathValue nested slices = %q, want %q", got, "1%2C2%2C3")
	}
}
