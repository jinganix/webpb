package webpb_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/runtime/go"
)

// TS query() expands plain-object entries regardless of key type (JS
// object keys are strings, sorted lexicographically: "1" < "10" < "2").
// Go Query used to dump a non-string-keyed map as one Go-syntax
// parameter (`m=map%5B1%3Aa%5D`) instead of expanding it.
func TestQueryIntKeyMapExpandsLikeTsObject(t *testing.T) {
	got := webpb.Query("?", map[string]any{"m": map[int32]string{2: "b", 1: "a", 10: "c"}})
	if want := "?m=1%2Ca&m=10%2Cc&m=2%2Cb"; got != want {
		t.Fatalf("int-key map query = %q, want %q", got, want)
	}
	got = webpb.Query("?", map[string]any{"m": map[bool]string{true: "x", false: "y"}})
	if want := "?m=false%2Cy&m=true%2Cx"; got != want {
		t.Fatalf("bool-key map query = %q, want %q", got, want)
	}
}

// TS String(Uint8Array) is one comma-joined decimal value; Go Query
// used to emit one parameter per byte.
func TestQueryBytesRenderAsSingleCsvValue(t *testing.T) {
	if got := webpb.Query("?", map[string]any{"data": []byte("hi")}); got != "?data=104%2C105" {
		t.Fatalf("bytes query = %q, want single csv value like TS", got)
	}
	if got := webpb.Query("?", map[string]any{"": []byte("hi")}); got != "?104%2C105" {
		t.Fatalf("flag bytes query = %q, want bare csv value like TS", got)
	}
	if got := webpb.Query("?", map[string]any{"data": []byte{}}); got != "" {
		t.Fatalf("empty bytes query = %q, want omitted", got)
	}
}
