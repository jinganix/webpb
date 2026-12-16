package webpb_test

import (
	"math"
	"testing"

	webpb "github.com/jinganix/webpb/runtime/go"
)

// fakeTimestamp mimics a protobuf well-known-type struct:
// exported fields carrying only protobuf tags, plus unexported state.
type fakeTimestamp struct {
	state   [3]uintptr
	Seconds int64 `protobuf:"varint,1,opt,name=seconds"`
	Nanos   int32 `protobuf:"varint,2,opt,name=nanos"`
}

type tsHolder struct {
	Ts *fakeTimestamp `webpb:"ts" json:"ts"`
}

func (h *tsHolder) WebpbClass() string   { return "H" }
func (h *tsHolder) WebpbContext() string { return "" }
func (h *tsHolder) WebpbMethod() string  { return "" }
func (h *tsHolder) WebpbPath() string    { return "" }

type blankHolder struct {
	_ string `webpb:"_"`
	V string `webpb:"v" json:"v"`
}

func (h *blankHolder) WebpbClass() string   { return "B" }
func (h *blankHolder) WebpbContext() string { return "" }
func (h *blankHolder) WebpbMethod() string  { return "" }
func (h *blankHolder) WebpbPath() string    { return "" }

func TestGoWellKnownStructRoundTrip(t *testing.T) {
	// Well-known-type structs carry only protobuf tags. Populate must
	// match incoming keys against those tag names, and ToAlias must
	// emit the alias map (wire keys), not the raw Go struct.
	h := &tsHolder{}
	if err := webpb.Populate(map[string]any{"ts": map[string]any{"seconds": int64(42), "nanos": int32(7)}}, h); err != nil {
		t.Fatalf("populate: %v", err)
	}
	if h.Ts == nil || h.Ts.Seconds != 42 || h.Ts.Nanos != 7 {
		t.Fatalf("well-known fields must populate, got %+v", h.Ts)
	}
	alias := webpb.ToAlias(&tsHolder{Ts: &fakeTimestamp{Seconds: 5, Nanos: 6}})
	nested, ok := alias["ts"].(map[string]any)
	if !ok || nested["seconds"] != int64(5) || nested["nanos"] != int32(6) {
		t.Fatalf("well-known field must alias to a wire map, got %#v", alias)
	}
}

func TestGoPopulateSkipsBlankField(t *testing.T) {
	// A blank-identifier field can never be set through reflection;
	// Populate must skip it instead of panicking.
	h := &blankHolder{}
	if err := webpb.Populate(map[string]any{"_": "x", "v": "y"}, h); err != nil {
		t.Fatalf("populate: %v", err)
	}
	if h.V != "y" {
		t.Fatalf("regular fields must still populate, got %q", h.V)
	}
	_ = webpb.ToAlias(h)
}

func TestGoInfPathValueSpelling(t *testing.T) {
	// TS String(Infinity) is "Infinity"; Go fmt prints "+Inf", which
	// urlEncode would further escape to %2BInf.
	if got := webpb.PathValue(math.Inf(1)); got != "Infinity" {
		t.Fatalf("PathValue(+Inf) = %q, want Infinity", got)
	}
	if got := webpb.PathValue(math.Inf(-1)); got != "-Infinity" {
		t.Fatalf("PathValue(-Inf) = %q, want -Infinity", got)
	}
	if got := webpb.PathValue(math.NaN()); got != "NaN" {
		t.Fatalf("PathValue(NaN) = %q, want NaN", got)
	}
}
