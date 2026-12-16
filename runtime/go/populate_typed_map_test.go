package webpb_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/runtime/go"
)

type StrMapMsg struct {
	Attrs map[string]string `webpb:"attrs" json:"attrs"`
}

func (StrMapMsg) WebpbClass() string   { return "StrMapMsg" }
func (StrMapMsg) WebpbContext() string { return "" }
func (StrMapMsg) WebpbMethod() string  { return "" }
func (StrMapMsg) WebpbPath() string    { return "" }

func TestPopulateTypedMap(t *testing.T) {
	msg := &StrMapMsg{}
	err := webpb.Populate(map[string]any{"attrs": map[string]string{"a": "b"}}, msg)
	if err != nil {
		t.Fatalf("Populate with map[string]string must be accepted like typed slices: %v", err)
	}
	if msg.Attrs["a"] != "b" {
		t.Fatalf("unexpected map %+v", msg.Attrs)
	}
}

type IntMapMsg struct {
	Counts map[string]int32 `webpb:"counts" json:"counts"`
}

func (IntMapMsg) WebpbClass() string   { return "IntMapMsg" }
func (IntMapMsg) WebpbContext() string { return "" }
func (IntMapMsg) WebpbMethod() string  { return "" }
func (IntMapMsg) WebpbPath() string    { return "" }

func TestPopulateTypedMapMismatchedValueType(t *testing.T) {
	msg := &IntMapMsg{}
	err := webpb.Populate(map[string]any{"counts": map[string]int{"a": 1}}, msg)
	if err != nil {
		t.Fatalf("Populate with map[string]int into map[string]int32 must convert like typed slices: %v", err)
	}
	if msg.Counts["a"] != 1 {
		t.Fatalf("unexpected map %+v", msg.Counts)
	}
}

type NestedHolder struct {
	Child *Nested `webpb:"child" json:"child"`
}

func (NestedHolder) WebpbClass() string   { return "NestedHolder" }
func (NestedHolder) WebpbContext() string { return "" }
func (NestedHolder) WebpbMethod() string  { return "" }
func (NestedHolder) WebpbPath() string    { return "" }

func TestPopulateNestedAnyKeyMap(t *testing.T) {
	msg := &NestedHolder{}
	err := webpb.Populate(map[string]any{"child": map[any]any{"a": "hi"}}, msg)
	if err != nil {
		t.Fatalf("Populate nested map[any]any (CBOR shape) must work: %v", err)
	}
	if msg.Child == nil || msg.Child.Note != "hi" {
		t.Fatalf("unexpected nested %+v", msg.Child)
	}
}

func TestPopulateAnyKeyMap(t *testing.T) {
	msg := &StrMapMsg{}
	err := webpb.Populate(map[string]any{"attrs": map[string]any{"a": "b"}}, msg)
	if err != nil {
		t.Fatalf("Populate with map[string]any must work: %v", err)
	}
	if msg.Attrs["a"] != "b" {
		t.Fatalf("unexpected map %+v", msg.Attrs)
	}
}
