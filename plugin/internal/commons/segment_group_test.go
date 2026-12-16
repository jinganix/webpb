package commons

import "testing"

func mustOf(t *testing.T, url string) SegmentGroup {
	t.Helper()
	group, err := Of(url)
	if err != nil {
		t.Fatalf("Of(%q): %v", url, err)
	}
	return group
}

func TestOf(t *testing.T) {
	t.Parallel()

	t.Run("should return empty group when url is empty", func(t *testing.T) {
		group := mustOf(t, "")
		if !group.IsEmpty() {
			t.Fatalf("expected empty group")
		}
	})

	t.Run("should parse query-only url when path contains equals", func(t *testing.T) {
		group := mustOf(t, "foo=bar&baz=qux")
		if group.IsEmpty() {
			t.Fatalf("expected query segments")
		}
		if len(group.QuerySegments()) != 2 {
			t.Fatalf("expected 2 query segments, got %d", len(group.QuerySegments()))
		}
	})

	t.Run("should keep slash in literal query values as one segment", func(t *testing.T) {
		group := mustOf(t, "/x?format=text/plain&u=https://a/b")
		if len(group.QuerySegments()) != 2 {
			t.Fatalf("expected 2 query segments, got %d: %+v", len(group.QuerySegments()), group.QuerySegments())
		}
		if got := group.QuerySegments()[0].Value(); got != "text/plain" {
			t.Fatalf("expected literal value text/plain, got %q", got)
		}
		if got := group.QuerySegments()[1].Value(); got != "https://a/b" {
			t.Fatalf("expected literal value https://a/b, got %q", got)
		}
	})

	t.Run("should parse query-only url with leading slash", func(t *testing.T) {
		group := mustOf(t, "/foo={bar}&baz=text/plain")
		if len(group.QuerySegments()) != 2 {
			t.Fatalf("expected 2 query segments, got %d", len(group.QuerySegments()))
		}
		if got := group.QuerySegments()[0].Key(); got != "foo" {
			t.Fatalf("expected key foo, got %q", got)
		}
		if got := group.QuerySegments()[1].Value(); got != "text/plain" {
			t.Fatalf("expected literal value text/plain, got %q", got)
		}
	})

	t.Run("should parse path and query segments when url has both", func(t *testing.T) {
		group := mustOf(t, "/api/{id}/items?sort=asc")
		if len(group.PathSegments()) != 1 {
			t.Fatalf("expected 1 path segment, got %d", len(group.PathSegments()))
		}
		if group.Suffix() != "/items" {
			t.Fatalf("expected suffix /items, got %q", group.Suffix())
		}
		if len(group.Segments()) != 2 {
			t.Fatalf("expected 2 total segments, got %d", len(group.Segments()))
		}
	})

	t.Run("should keep dash and dot in query keys", func(t *testing.T) {
		group := mustOf(t, "/api/items?x-key=1&y.key=2")
		segs := group.QuerySegments()
		if len(segs) != 2 {
			t.Fatalf("expected 2 query segments, got %d", len(segs))
		}
		if segs[0].Key() != "x-key" || segs[1].Key() != "y.key" {
			t.Fatalf("unexpected query keys %q %q", segs[0].Key(), segs[1].Key())
		}
	})

	t.Run("should error on fragment in template", func(t *testing.T) {
		for _, url := range []string{"/x/{id}#frag", "#frag", "/x?u=a#b"} {
			if _, err := Of(url); err == nil {
				t.Fatalf("expected fragment error for %q", url)
			}
		}
		// Percent-encoded '#' stays a literal.
		mustOf(t, "/x/{id}%23frag")
	})

	t.Run("should error on empty segment in path portion", func(t *testing.T) {
		for _, url := range []string{"/a//b", "//", "/a//b?u=https://a/b", "/x/{id}//y"} {
			if _, err := Of(url); err == nil {
				t.Fatalf("expected empty-segment error for %q", url)
			}
		}
		// A "//" in a literal query value or a scheme URL is not an
		// empty path segment.
		mustOf(t, "/cb?u=https://a/b")
		mustOf(t, "https://abc/x")
	})

	t.Run("should error on unbalanced braces", func(t *testing.T) {
		for _, url := range []string{"/api/{id", "/api/id}", "/api/{a/b}"} {
			if _, err := Of(url); err == nil {
				t.Fatalf("expected error for %q", url)
			}
		}
	})
}

// Two accessor segments under one query key can never bind on the Java
// server (updateMessage reads one parameter list per key), so the
// template must be rejected at parse time instead of generating an
// endpoint whose every request throws or cross-assigns values.
func TestDuplicateQueryKeyRejected(t *testing.T) {
	t.Parallel()
	for _, url := range []string{
		"/x/{v}?w={w}&w={v}",
		"/x/{v}?w={w}&w={w}",
		"/x/{v}?w=1&w={v}",
	} {
		if _, err := Of(url); err == nil {
			t.Fatalf("Of(%q) must reject duplicate query key", url)
		}
	}
	// Flag-only segments carry no key and may repeat.
	if group, err := Of("/x/{v}?debug&debug"); err != nil || len(group.QuerySegments()) != 2 {
		t.Fatalf("repeated flag segments must parse: %v %v", group, err)
	}
	// Distinct keys are unaffected.
	if _, err := Of("/x/{v}?w={w}&u={v}"); err != nil {
		t.Fatalf("distinct keys must parse: %v", err)
	}
}

// A query key equal to a path accessor reads the path value into the
// query field server-side (both merge into one lookup map), so the
// template must be rejected at parse time.
func TestPathQueryKeyCollisionRejected(t *testing.T) {
	t.Parallel()
	for _, url := range []string{
		"/x/{id}?id={q}",
		"/x/{id}?id={id}",
		"/x/{id}?{id}",
		"/x/{a.b}?a.b={q}",
	} {
		if _, err := Of(url); err == nil {
			t.Fatalf("Of(%q) must reject path/query key collision", url)
		}
	}
	// A literal query segment never reads the merged map, so its key
	// may coincide with a path accessor.
	if _, err := Of("/x/{id}?id=1"); err != nil {
		t.Fatalf("literal query key colliding with path accessor must parse: %v", err)
	}
	// The same field bound in path and under a different query key is fine.
	if _, err := Of("/x/{id}?u={id}"); err != nil {
		t.Fatalf("path accessor reused under distinct query key must parse: %v", err)
	}
}

// A key-less literal segment ending in '=' (?q=) is an empty query
// value the TS client cannot render while Java/Go emit it verbatim;
// reject it in the shared parser so all generators fail identically.
func TestEmptyQueryValueSegmentRejected(t *testing.T) {
	t.Parallel()
	for _, url := range []string{"/x/{v}?q=", "/x/{v}?=", "/x/{v}?q=&r={v}"} {
		if _, err := Of(url); err == nil {
			t.Fatalf("Of(%q) must reject the empty query value", url)
		}
	}
	// The flag form and a keyed empty-looking literal stay valid, as
	// does a key-less accessor.
	for _, url := range []string{"/x/{v}?q", "/x/{v}?q=a=", "/x/{v}?={w}"} {
		if _, err := Of(url); err != nil {
			t.Fatalf("Of(%q) must parse: %v", url, err)
		}
	}
}

// A backslash in the path portion is read as '/' by WHATWG URL
// parsers (fetch) and normalized to '/' by servlet containers, so a
// route declared with one (/a\b/{v}) can never match the requested
// URL. Query literals keep the backslash (percent-encoded), so only
// the path portion is rejected.
func TestBackslashInPathTemplateRejected(t *testing.T) {
	t.Parallel()
	for _, url := range []string{`/a\b/{v}`, `/a/{v}\d`, `\a/{v}`} {
		if _, err := Of(url); err == nil {
			t.Fatalf("Of(%q) must reject a backslash in the path portion", url)
		}
	}
	for _, url := range []string{`/x/{v}?next=a\b`} {
		if _, err := Of(url); err != nil {
			t.Fatalf("Of(%q) must parse: %v", url, err)
		}
	}
}

// Control characters can never appear raw in a URL (the Java runtime
// rejects them in isValidPath), so templates carrying them are
// rejected at parse time instead of generating unusable endpoints.
func TestControlCharacterInTemplateRejected(t *testing.T) {
	t.Parallel()
	for _, url := range []string{"/a\tb/{v}", "/x/{v}?q=a\nb", "/x/{v}?q=\x7f"} {
		if _, err := Of(url); err == nil {
			t.Fatalf("Of(%q) must reject control characters", url)
		}
	}
}
