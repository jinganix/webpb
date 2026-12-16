package webpb_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/runtime/go"
)

type nested struct {
	Name string `webpb:"name" json:"name"`
}

type msg struct {
	Nested *nested `webpb:"nested" json:"nested"`
	Count  int32   `webpb:"count" json:"count"`
}

func (m *msg) WebpbClass() string   { return "Msg" }
func (m *msg) WebpbContext() string { return "" }
func (m *msg) WebpbMethod() string  { return "GET" }
func (m *msg) WebpbPath() string    { return "" }

func TestGoGetterReadsStructFields(t *testing.T) {
	m := &msg{Nested: &nested{Name: "x"}}
	if got := webpb.Getter(m, "Nested.Name"); got != "x" {
		t.Fatalf("Getter on struct pointer = %v, want x", got)
	}
}

func TestGoPopulateRejectsOverflow(t *testing.T) {
	m := &msg{}
	if err := webpb.Populate(map[string]any{"count": float64(3000000000)}, m); err == nil {
		t.Fatal("int32 field populated with 3e9 must error instead of truncating")
	}
}
