package webpb_test

import (
	"math"
	"testing"

	webpb "github.com/jinganix/webpb/runtime/go"
)

type populateNumericMsg struct {
	Count int32  `webpb:"count" json:"count"`
	Data  []byte `webpb:"data" json:"data"`
}

func (m *populateNumericMsg) WebpbClass() string   { return "Msg" }
func (m *populateNumericMsg) WebpbContext() string { return "" }
func (m *populateNumericMsg) WebpbMethod() string  { return "" }
func (m *populateNumericMsg) WebpbPath() string    { return "" }

// plain mimics a well-known-type struct (anypb.Any): no webpb tags and
// not a webpb.Message, so ToAlias passes it through as-is.
type plain struct {
	TypeUrl string
	Value   []byte
}

type populateAnyMsg struct {
	Payload *plain `webpb:"payload" json:"payload"`
}

func (m *populateAnyMsg) WebpbClass() string   { return "AnyMsg" }
func (m *populateAnyMsg) WebpbContext() string { return "" }
func (m *populateAnyMsg) WebpbMethod() string  { return "" }
func (m *populateAnyMsg) WebpbPath() string    { return "" }

func TestAnyFieldRoundTrip(t *testing.T) {
	src := &populateAnyMsg{Payload: &plain{TypeUrl: "type.googleapis.com/x", Value: []byte("hi")}}
	alias := webpb.ToAlias(src)
	dst := &populateAnyMsg{}
	if err := webpb.Populate(alias, dst); err != nil {
		t.Fatalf("Any field ToAlias->Populate round-trip must not error: %v (alias=%#v)", err, alias)
	}
	if dst.Payload == nil || dst.Payload.TypeUrl != "type.googleapis.com/x" || string(dst.Payload.Value) != "hi" {
		t.Fatalf("Any field lost in round-trip: %+v", dst.Payload)
	}
}

func TestPopulateUnpaddedBase64Bytes(t *testing.T) {
	m := &populateNumericMsg{}
	if err := webpb.Populate(map[string]any{"data": "aGVsbG8"}, m); err != nil {
		t.Fatalf("unpadded base64 must decode like Jackson does: %v", err)
	}
	if string(m.Data) != "hello" {
		t.Fatalf("unpadded base64 decoded to %q, want hello", m.Data)
	}
}

func TestPopulateInvalidBase64StringRejected(t *testing.T) {
	m := &populateNumericMsg{}
	if err := webpb.Populate(map[string]any{"data": "not!base64!"}, m); err == nil {
		t.Fatalf("invalid base64 bytes value must error instead of silently taking the raw string, got %q", m.Data)
	}
}

func TestPopulateFractionalFloatToIntRejected(t *testing.T) {
	m := &populateNumericMsg{}
	if err := webpb.Populate(map[string]any{"count": 1.9}, m); err == nil {
		t.Fatalf("fractional float 1.9 into int32 must error instead of truncating to %d", m.Count)
	}
}

func TestPopulateNaNToIntRejected(t *testing.T) {
	m := &populateNumericMsg{}
	if err := webpb.Populate(map[string]any{"count": math.NaN()}, m); err == nil {
		t.Fatalf("NaN into int32 must error instead of converting to %d", m.Count)
	}
}
