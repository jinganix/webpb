package webpb_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/runtime/go"
)

type sliceQueryMsg struct {
	Tags  []string          `webpb:"tags" json:"tags"`
	Nums  []int32           `webpb:"nums" json:"nums"`
	Items []*sliceNestedMsg `webpb:"items" json:"items"`
}

type sliceNestedMsg struct {
	V string `webpb:"v" json:"v"`
}

func (m *sliceQueryMsg) WebpbClass() string   { return "SliceQueryMsg" }
func (m *sliceQueryMsg) WebpbMethod() string  { return "GET" }
func (m *sliceQueryMsg) WebpbContext() string { return "" }
func (m *sliceQueryMsg) WebpbPath() string    { return "" }

func (m *sliceNestedMsg) WebpbClass() string   { return "SliceNestedMsg" }
func (m *sliceNestedMsg) WebpbMethod() string  { return "GET" }
func (m *sliceNestedMsg) WebpbContext() string { return "" }
func (m *sliceNestedMsg) WebpbPath() string    { return "" }

func TestGoQueryEmptyKeyFlag(t *testing.T) {
	got := webpb.Query("?", map[string]any{"": "debug", "a": "1"})
	t.Logf("query empty key: %s", got)
	if got != "?debug&a=1" {
		t.Fatalf("empty key flag must emit bare value like TS/Java, got %q", got)
	}
}

func TestGoPopulateTypedSlices(t *testing.T) {
	m := &sliceQueryMsg{}
	err := webpb.Populate(map[string]any{
		"tags": []string{"a", "b"},
		"nums": []int32{1, 2},
	}, m)
	if err != nil {
		t.Fatalf("Populate with typed slices: %v (%+v)", err, m)
	}
	if len(m.Tags) != 2 || m.Tags[0] != "a" || len(m.Nums) != 2 || m.Nums[1] != 2 {
		t.Fatalf("typed slices not populated: %+v", m)
	}
}

func TestGoPopulateTypedSliceOfMaps(t *testing.T) {
	m := &sliceQueryMsg{}
	err := webpb.Populate(map[string]any{
		"items": []map[string]any{{"v": "x"}},
	}, m)
	if err != nil {
		t.Fatalf("Populate with []map slice: %v", err)
	}
	if len(m.Items) != 1 || m.Items[0].V != "x" {
		t.Fatalf("items not populated: %+v", m.Items)
	}
}
