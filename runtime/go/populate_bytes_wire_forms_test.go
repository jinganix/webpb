package webpb_test

import (
	"bytes"
	"testing"

	webpb "github.com/jinganix/webpb/runtime/go"
)

type bytesProbeMessage struct {
	Data []byte `webpb:"data" json:"data"`
}

func (m *bytesProbeMessage) WebpbClass() string   { return "BytesProbe" }
func (m *bytesProbeMessage) WebpbContext() string { return "" }
func (m *bytesProbeMessage) WebpbMethod() string  { return "GET" }
func (m *bytesProbeMessage) WebpbPath() string    { return "" }

// The TS runtime's bytesFromAlias accepts the URL-safe alphabet and
// number arrays; Populate must accept the same wire forms instead of
// failing only on the Go client.
func TestPopulateBytesAcceptsUrlSafeAndNumberArrayForms(t *testing.T) {
	m := &bytesProbeMessage{}
	if err := webpb.Populate(map[string]any{"data": "-__-"}, m); err != nil {
		t.Fatalf("url-safe populate: %v", err)
	}
	if !bytes.Equal(m.Data, []byte{0xfb, 0xff, 0xfe}) {
		t.Fatalf("url-safe bytes = %x, want fffbfe", m.Data)
	}
	m2 := &bytesProbeMessage{}
	if err := webpb.Populate(map[string]any{"data": []any{1.0, 2.0, 255.0}}, m2); err != nil {
		t.Fatalf("number array populate: %v", err)
	}
	if !bytes.Equal(m2.Data, []byte{1, 2, 255}) {
		t.Fatalf("number array bytes = %v, want [1 2 255]", m2.Data)
	}
	if err := webpb.Populate(map[string]any{"data": []any{256.0}}, &bytesProbeMessage{}); err == nil {
		t.Fatal("out-of-range byte element must be rejected")
	}
	if err := webpb.Populate(map[string]any{"data": []any{1.5}}, &bytesProbeMessage{}); err == nil {
		t.Fatal("fractional byte element must be rejected")
	}
}
