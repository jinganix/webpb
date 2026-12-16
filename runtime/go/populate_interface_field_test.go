package webpb_test

import (
	"testing"

	"github.com/jinganix/webpb/runtime/go"
)

type anyFieldMsg struct {
	Name  string `webpb:"name"`
	Data  any    `webpb:"data"`
	Count int32  `webpb:"count"`
}

func (m *anyFieldMsg) WebpbClass() string   { return "AnyFieldMsg" }
func (m *anyFieldMsg) WebpbContext() string { return "" }
func (m *anyFieldMsg) WebpbMethod() string  { return "GET" }
func (m *anyFieldMsg) WebpbPath() string    { return "/x" }

// An any-typed field must round-trip: ToAlias emits it verbatim, so
// Populate has to accept it back instead of failing the whole message
// with "unsupported kind interface" (and dropping later fields).
func TestGoPopulateInterfaceFieldRoundTrip(t *testing.T) {
	src := &anyFieldMsg{Name: "n", Data: map[string]any{"k": "v"}, Count: 3}
	target := &anyFieldMsg{}
	if err := webpb.Populate(webpb.ToAlias(src), target); err != nil {
		t.Fatalf("round-trip populate: %v", err)
	}
	if target.Name != "n" || target.Count != 3 {
		t.Fatalf("scalar fields lost: %+v", target)
	}
	data, ok := target.Data.(map[string]any)
	if !ok || data["k"] != "v" {
		t.Fatalf("any field not populated: %#v", target.Data)
	}

	// Direct wire-form populate with a scalar any value.
	target2 := &anyFieldMsg{}
	if err := webpb.Populate(map[string]any{"data": "plain", "count": float64(2)}, target2); err != nil {
		t.Fatalf("populate scalar any: %v", err)
	}
	if target2.Data != "plain" || target2.Count != 2 {
		t.Fatalf("unexpected populate result: %+v", target2)
	}
}
