package webpb_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/runtime/go"
)

// Generated WebpbPath methods render query placeholders through
// QuerySegment/JoinQuery: repeated fields expand to one key=value per
// element (TS query() / Java parity) instead of PathValue's
// comma-joined single parameter, and empty values omit the segment.
func TestQuerySegmentRepeatedExpandsPerElement(t *testing.T) {
	if got := webpb.QuerySegment("ids", []int32{1, 2, 3}); got != "ids=1&ids=2&ids=3" {
		t.Fatalf("repeated query segment = %q, want one pair per element", got)
	}
	if got := webpb.JoinQuery("?", webpb.QuerySegment("ids", []int32{1, 2}), "format=text/plain"); got != "?ids=1&ids=2&format=text/plain" {
		t.Fatalf("JoinQuery = %q, want segments joined in order with literals verbatim", got)
	}
}

func TestQuerySegmentOmitsEmptyValues(t *testing.T) {
	empty := ""
	if got := webpb.QuerySegment("q", &empty); got != "" {
		t.Fatalf("empty string segment = %q, want omitted", got)
	}
	if got := webpb.QuerySegment("ids", []int32{}); got != "" {
		t.Fatalf("empty slice segment = %q, want omitted", got)
	}
	var nilStr *string
	if got := webpb.QuerySegment("q", nilStr); got != "" {
		t.Fatalf("nil pointer segment = %q, want omitted", got)
	}
	if got := webpb.JoinQuery("?", "", ""); got != "" {
		t.Fatalf("JoinQuery of only empty segments = %q, want no prefix", got)
	}
	if got := webpb.JoinQuery("?", webpb.QuerySegment("q", &empty), "debug"); got != "?debug" {
		t.Fatalf("JoinQuery with omitted first segment = %q, want ?debug", got)
	}
}

type querySegmentNested struct {
	Ids []int32
}

func TestPathFieldValueReturnsRawRepeatedField(t *testing.T) {
	m := &querySegmentNested{Ids: []int32{4, 5}}
	wrapper := struct{ N *querySegmentNested }{N: m}
	got := webpb.PathFieldValue(wrapper, "N.Ids")
	ids, ok := got.([]int32)
	if !ok || len(ids) != 2 || ids[0] != 4 || ids[1] != 5 {
		t.Fatalf("PathFieldValue = %#v, want raw []int32{4, 5}", got)
	}
	if got := webpb.QuerySegment("ids", webpb.PathFieldValue(&querySegmentNested{}, "Ids")); got != "" {
		t.Fatalf("nil slice query segment = %q, want omitted", got)
	}
	empty := &struct{ N *querySegmentNested }{}
	if got := webpb.PathFieldValue(empty, "N.Ids"); got != nil {
		t.Fatalf("PathFieldValue through nil intermediate = %#v, want nil", got)
	}
	if got := webpb.QuerySegment("ids", webpb.PathFieldValue(wrapper, "N.Ids")); got != "ids=4&ids=5" {
		t.Fatalf("dotted repeated query segment = %q, want ids=4&ids=5", got)
	}
}
