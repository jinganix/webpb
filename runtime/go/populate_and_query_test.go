package webpb_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/runtime/go"
)

type IntKeyMap struct {
	Counts map[int32]string `webpb:"a" json:"a"`
}

func (IntKeyMap) WebpbClass() string   { return "IntKeyMap" }
func (IntKeyMap) WebpbContext() string { return "" }
func (IntKeyMap) WebpbMethod() string  { return "" }
func (IntKeyMap) WebpbPath() string    { return "" }

type MsgMap struct {
	Items map[string]*Nested `webpb:"m" json:"m"`
}

func (MsgMap) WebpbClass() string   { return "MsgMap" }
func (MsgMap) WebpbContext() string { return "" }
func (MsgMap) WebpbMethod() string  { return "" }
func (MsgMap) WebpbPath() string    { return "" }

func TestPopulateIntMapKey(t *testing.T) {
	msg := &IntKeyMap{}
	if err := webpb.Populate(map[string]any{"a": map[string]any{"1": "x", "2": "y"}}, msg); err != nil {
		t.Fatalf("populate: %v", err)
	}
	if msg.Counts[1] != "x" || msg.Counts[2] != "y" {
		t.Fatalf("unexpected map %+v", msg.Counts)
	}
}

func TestPopulateIntMapKeyInvalidReturnsError(t *testing.T) {
	msg := &IntKeyMap{}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panicked: %v", r)
		}
	}()
	if err := webpb.Populate(map[string]any{"a": map[string]any{"bad": "x"}}, msg); err == nil {
		t.Fatal("expected error for bad int key")
	}
}

func TestQuerySorted(t *testing.T) {
	// Keep parity with runtime/ts/test/encoding_conformance.test.ts: same params same URL.
	got := webpb.Query("?", map[string]any{"b": "2", "a": "1", "c": "3"})
	want := "?a=1&b=2&c=3"
	if got != want {
		t.Fatalf("query mismatch\nwant %s\ngot  %s", want, got)
	}
	got = webpb.Query("", map[string]any{"sort": map[string]string{"b": "asc", "a": "desc"}})
	// inner keys sorted: a before b
	want = "sort=a%2Cdesc&sort=b%2Casc"
	if got != want {
		t.Fatalf("inner sort mismatch\nwant %s\ngot  %s", want, got)
	}
}

func TestQueryGenericSliceParity(t *testing.T) {
	// Cross-language lock: same as TS query("?", { ids: ["1", "2"] }).
	got := webpb.Query("?", map[string]any{"ids": []any{"1", "2"}})
	want := "?ids=1&ids=2"
	if got != want {
		t.Fatalf("generic slice mismatch\nwant %s\ngot  %s", want, got)
	}
	got = webpb.Query("?", map[string]any{"ids": []int{1, 2}})
	if got != want {
		t.Fatalf("int slice mismatch\nwant %s\ngot  %s", want, got)
	}
	got = webpb.Query("?", map[string]any{"ids": [2]string{"1", "2"}})
	if got != want {
		t.Fatalf("array mismatch\nwant %s\ngot  %s", want, got)
	}
	if webpb.Query("?", map[string]any{"ids": []any{}}) != "" {
		t.Fatal("expected empty query for empty generic slice")
	}
}

func TestToAliasNonStringKeyUsesStringMap(t *testing.T) {
	msg := &IntKeyMap{Counts: map[int32]string{2: "y", 1: "x"}}
	alias := webpb.ToAlias(msg)
	inner, ok := alias["a"].(map[string]any)
	if !ok {
		t.Fatalf("expected map[string]any, got %T (%v)", alias["a"], alias["a"])
	}
	if inner["1"] != "x" || inner["2"] != "y" {
		t.Fatalf("unexpected int-key map %+v", inner)
	}
}

func TestQueryGenericMapParity(t *testing.T) {
	// M1 lock with runtime/ts/test/encoding_conformance.test.ts: same params same URL.
	// TS: query("?", { sort: { a: "desc" } }) === "?sort=a%2Cdesc".
	got := webpb.Query("?", map[string]any{"sort": map[string]any{"a": "desc"}})
	want := "?sort=a%2Cdesc"
	if got != want {
		t.Fatalf("generic map mismatch\nwant %s\ngot  %s", want, got)
	}
	// Arbitrary value Sprint: int values encode like TS String(value).
	got = webpb.Query("", map[string]any{"sort": map[string]int{"a": 1}})
	want = "sort=a%2C1"
	if got != want {
		t.Fatalf("generic int map mismatch\nwant %s\ngot  %s", want, got)
	}
	// Empty (""/nil) inner values only push key, like TS null/"" branch.
	got = webpb.Query("", map[string]any{"sort": map[string]any{"a": "", "b": nil}})
	want = "sort=a&sort=b"
	if got != want {
		t.Fatalf("generic empty map mismatch\nwant %s\ngot  %s", want, got)
	}
}

func TestQuerySkipsFuncChan(t *testing.T) {
	// S1 lock with TS: function params are omitted.
	got := webpb.Query("", map[string]any{
		"a":  1,
		"fn": func() {},
		"ch": make(chan int),
		"b":  2,
	})
	want := "a=1&b=2"
	if got != want {
		t.Fatalf("func/chan skip mismatch\nwant %s\ngot  %s", want, got)
	}
}

func TestToAliasMapMessageParity(t *testing.T) {
	// S2 lock with TS map<string,Message>: nested messages inside maps recurse.
	msg := &MsgMap{Items: map[string]*Nested{"k": {Note: "n"}}}
	alias := webpb.ToAlias(msg)
	inner, ok := alias["m"].(map[string]any)
	if !ok {
		t.Fatalf("expected map[string]any, got %T (%v)", alias["m"], alias["m"])
	}
	if len(inner) != 1 {
		t.Fatalf("unexpected map len %+v", inner)
	}
	nested, ok := inner["k"].(map[string]any)
	if !ok {
		t.Fatalf("expected nested map[string]any, got %T (%v)", inner["k"], inner["k"])
	}
	if nested["a"] != "n" {
		t.Fatalf("unexpected nested message %+v", nested)
	}
}

func TestPathValueDereferencesAndEncodes(t *testing.T) {
	id := int32(42)
	if got := webpb.PathValue(&id); got != "42" {
		t.Fatalf("pointer PathValue = %q, want 42", got)
	}
	name := "a/b&c"
	if got := webpb.PathValue(&name); got != "a%2Fb%26c" {
		t.Fatalf("encoded PathValue = %q, want a%%2Fb%%26c", got)
	}
	var nilPtr *string
	if got := webpb.PathValue(nilPtr); got != "" {
		t.Fatalf("nil PathValue = %q, want empty", got)
	}
	if got := webpb.PathValue("plain"); got != "plain" {
		t.Fatalf("plain PathValue = %q", got)
	}
}

func TestQueryDereferencesPointerValues(t *testing.T) {
	id := int32(7)
	tag := "x y"
	got := webpb.Query("?", map[string]any{"id": &id, "tag": &tag, "ids": []*int32{&id}})
	want := "?id=7&ids=7&tag=x%20y"
	if got != want {
		t.Fatalf("pointer query mismatch\nwant %s\ngot  %s", want, got)
	}
	var nilPtr *int32
	if got := webpb.Query("?", map[string]any{"id": nilPtr}); got != "" {
		t.Fatalf("nil pointer query = %q, want empty", got)
	}
}

func TestPopulateNilSliceAndMapElements(t *testing.T) {
	msg := &MsgMap{}
	if err := webpb.Populate(map[string]any{"m": map[string]any{"k": nil, "j": map[string]any{"a": "n"}}}, msg); err != nil {
		t.Fatalf("populate nil map value: %v", err)
	}
	if msg.Items["k"] != nil {
		t.Fatalf("expected nil map entry, got %+v", msg.Items["k"])
	}
	if msg.Items["j"] == nil || msg.Items["j"].Note != "n" {
		t.Fatalf("expected populated nested, got %+v", msg.Items["j"])
	}
}

type SliceMsg struct {
	Items []*Nested `webpb:"m" json:"m"`
	Nums  []int32   `webpb:"n" json:"n"`
}

func (SliceMsg) WebpbClass() string   { return "SliceMsg" }
func (SliceMsg) WebpbContext() string { return "" }
func (SliceMsg) WebpbMethod() string  { return "" }
func (SliceMsg) WebpbPath() string    { return "" }

// ToAlias emits nil for a nil slice element; Populate must accept its own
// output back (round-trip), leaving the element nil / zero.
func TestPopulateRoundTripsNilSliceElements(t *testing.T) {
	src := &SliceMsg{Items: []*Nested{nil, {Note: "x"}}, Nums: []int32{0, 3}}
	alias := webpb.ToAlias(src)
	dst := &SliceMsg{}
	if err := webpb.Populate(alias, dst); err != nil {
		t.Fatalf("round-trip populate: %v (alias=%v)", err, alias)
	}
	if len(dst.Items) != 2 || dst.Items[0] != nil || dst.Items[1] == nil || dst.Items[1].Note != "x" {
		t.Fatalf("round-trip items mismatch: %+v", dst.Items)
	}
	if len(dst.Nums) != 2 || dst.Nums[0] != 0 || dst.Nums[1] != 3 {
		t.Fatalf("round-trip nums mismatch: %v", dst.Nums)
	}
	manual := &SliceMsg{}
	if err := webpb.Populate(map[string]any{"n": []any{nil, float64(5)}}, manual); err != nil {
		t.Fatalf("populate nil int element: %v", err)
	}
	if len(manual.Nums) != 2 || manual.Nums[0] != 0 || manual.Nums[1] != 5 {
		t.Fatalf("nil int element mismatch: %v", manual.Nums)
	}
}

type PathOuter struct {
	Inner *Nested  `webpb:"inner" json:"inner"`
	Tags  []string `webpb:"tags" json:"tags"`
	ID    *int32   `webpb:"id" json:"id"`
}

func TestPathFieldNilIntermediateRendersEmpty(t *testing.T) {
	outer := &PathOuter{}
	if got := webpb.PathField(outer, "Inner.Note"); got != "" {
		t.Fatalf("nil intermediate PathField = %q, want empty", got)
	}
	outer.Inner = &Nested{Note: "a/b"}
	if got := webpb.PathField(outer, "Inner.Note"); got != "a%2Fb" {
		t.Fatalf("nested PathField = %q, want a%%2Fb", got)
	}
	if got := webpb.PathField(outer, "Missing.Note"); got != "" {
		t.Fatalf("missing field PathField = %q, want empty", got)
	}
}

func TestPathValueJoinsSliceValues(t *testing.T) {
	if got := webpb.PathValue([]string{"a", "b"}); got != "a%2Cb" {
		t.Fatalf("slice PathValue = %q, want a%%2Cb", got)
	}
	outer := &PathOuter{Tags: []string{"x y", "z"}}
	if got := webpb.PathField(outer, "Tags"); got != "x%20y%2Cz" {
		t.Fatalf("slice field PathField = %q, want x%%20y%%2Cz", got)
	}
}
