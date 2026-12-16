package commons

import "testing"

func TestOfEmptyKeyAccessorAndBracketKey(t *testing.T) {
	group := mustOf(t, "/x?={v}&ids[]={ids}&debug")
	segs := group.QuerySegments()
	if len(segs) != 3 {
		t.Fatalf("expected 3 query segments, got %+v", segs)
	}
	if segs[0].Key() != "" || !segs[0].IsAccessor() || segs[0].Value() != "v" {
		t.Fatalf("empty-key placeholder must parse as accessor v, got key=%q value=%q accessor=%v",
			segs[0].Key(), segs[0].Value(), segs[0].IsAccessor())
	}
	if segs[1].Key() != "ids[]" || !segs[1].IsAccessor() || segs[1].Value() != "ids" {
		t.Fatalf("bracket key must parse, got key=%q value=%q accessor=%v",
			segs[1].Key(), segs[1].Value(), segs[1].IsAccessor())
	}
	if segs[2].Key() != "" || segs[2].Value() != "debug" || segs[2].IsAccessor() {
		t.Fatalf("flag segment must stay a literal, got key=%q value=%q accessor=%v",
			segs[2].Key(), segs[2].Value(), segs[2].IsAccessor())
	}
}
