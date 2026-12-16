package gogen

import "testing"

func TestPathExprEscapesLiteralPercentInQuery(t *testing.T) {
	format, args, queries, err := pathExpr("m", "/x?a=100%25&b={id}")
	if err != nil {
		t.Fatal(err)
	}
	// The path format carries no query part: the literal percent stays
	// verbatim in its own segment expression (never Sprintf-escaped),
	// and the accessor renders through QuerySegment with the raw field.
	if want := "/x"; format != want {
		t.Fatalf("format mismatch\nwant %s\ngot  %s", want, format)
	}
	if len(args) != 0 {
		t.Fatalf("unexpected args: %v", args)
	}
	wantQueries := []string{`"a=100%25"`, `webpb.QuerySegment("b", m.Id)`}
	if len(queries) != len(wantQueries) {
		t.Fatalf("unexpected queries: %v", queries)
	}
	for i, want := range wantQueries {
		if queries[i] != want {
			t.Fatalf("query %d mismatch\nwant %s\ngot  %s", i, want, queries[i])
		}
	}
}
