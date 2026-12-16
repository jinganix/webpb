package webpb_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/runtime/go"
)

// An empty inner map key emits nothing in TS query() (the
// plain-object branch guards on the key) and in the Go generic map
// branch; the typed map[string]string branch used to emit "k=,v"
// for the same input. Align it with the other two.
func TestQueryTypedMapEmptyInnerKeySkipped(t *testing.T) {
	got := webpb.Query("?", map[string]any{
		"k": map[string]string{"": "v", "a": "1"},
	})
	if got != "?k=a%2C1" {
		t.Fatalf("empty inner key must be skipped like TS query(): got %q", got)
	}
	got = webpb.Query("?", map[string]any{
		"k": map[string]any{"": "v", "a": "1"},
	})
	if got != "?k=a%2C1" {
		t.Fatalf("generic map empty inner key parity: got %q", got)
	}
}
