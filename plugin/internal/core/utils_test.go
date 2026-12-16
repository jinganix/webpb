package core

import "testing"

func TestNormalize(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"":                    "",
		"/":                   "/",
		"/foo/":               "/foo",
		"foo/bar/":            "/foo/bar",
		"http://example.com/": "http://example.com",
		// A trailing '/' in the query is literal data (?next=/home/),
		// not a path separator: only the part before '?' is trimmed.
		"/x?next=/home/":             "/x?next=/home/",
		"/x?u=https://a/b/":          "/x?u=https://a/b/",
		"/x/?q={v}":                  "/x?q={v}",
		"http://example.com/x?u=/b/": "http://example.com/x?u=/b/",
	}
	for input, want := range cases {
		if got := Normalize(input); got != want {
			t.Fatalf("Normalize(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestCapitalize(t *testing.T) {
	t.Parallel()
	if Capitalize("") != "" {
		t.Fatal("expected empty string")
	}
	if Capitalize("foo") != "Foo" {
		t.Fatalf("expected Foo, got %q", Capitalize("foo"))
	}
}

func TestToBase52(t *testing.T) {
	t.Parallel()
	if ToBase52(0) == "" {
		t.Fatal("expected non-empty base52 for zero")
	}
	if ToBase52(52) == ToBase52(0) {
		t.Fatal("expected different values for different inputs")
	}
}
