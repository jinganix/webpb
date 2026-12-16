package webpb_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/runtime/go"
)

func TestGetterSliceIndex(t *testing.T) {
	if got := webpb.Getter([]string{"a", "b"}, "1"); got != "b" {
		t.Fatalf("Getter slice index = %v, want b (TS getter walks arrays)", got)
	}
	if got := webpb.Getter(map[string][]int{"a": {10, 20}}, "a.1"); got != 20 {
		t.Fatalf("Getter nested slice = %v, want 20", got)
	}
	if got := webpb.Getter([]string{"a"}, "5"); got != nil {
		t.Fatalf("Getter out of range = %v, want nil", got)
	}
	if got := webpb.Getter([]string{"a"}, "-1"); got != nil {
		t.Fatalf("Getter negative index = %v, want nil", got)
	}
	type holder struct{ Tags []string }
	if got := webpb.PathField(holder{Tags: []string{"x", "y"}}, "Tags.1"); got != "y" {
		t.Fatalf("PathField slice index = %q, want y", got)
	}
	if got := webpb.PathField(holder{Tags: []string{"x"}}, "Tags.9"); got != "" {
		t.Fatalf("PathField slice OOB = %q, want empty", got)
	}
}
