package commons

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	// Exclude '}' as well as '/' so adjacent placeholders in one
	// segment ({a}{b}, {name}.{ext}) match as two placeholders
	// instead of one greedy match with accessor "a}{b".
	pathPattern = regexp.MustCompile(`\{[^}/]+}`)
	// Key allows an empty key (?={v} flag-style placeholder) and keys
	// outside [\w.-] such as ids[]; a `*` key plus the required `=` keeps
	// plain flag segments (?debug) parsing as key-less literals. The
	// value allows '/' so literal values like ?format=text/plain or
	// ?u=https://a/b stay one segment instead of being mangled into
	// extra flag segments; a placeholder followed by '/...' then hits
	// the embedded-placeholder rejection below instead of silently
	// splitting.
	queryPattern = regexp.MustCompile(`(?:([^\s/?&={}]*)=)?([^?&]+)&?`)
)

// SegmentGroup groups UrlSegment values captured from a URL.
type SegmentGroup struct {
	pathSegments  []UrlSegment
	suffix        string
	querySegments []UrlSegment
	segments      []UrlSegment
}

// Of parses a URL into a SegmentGroup.
func Of(url string) (SegmentGroup, error) {
	group := SegmentGroup{}
	if url == "" {
		return group, nil
	}
	// A raw '#' starts the URL fragment, which HTTP clients never send
	// to the server: a template carrying one (/x/{id}#frag) would
	// generate an endpoint that can never match. Literal '#' must be
	// percent-encoded as %23.
	// Control characters can never appear raw in a URL: the Java
	// runtime rejects them in isValidPath while TS/Go would emit them
	// verbatim into the request line. Reject at parse time.
	for i := 0; i < len(url); i++ {
		if url[i] < 0x20 || url[i] == 0x7f {
			return SegmentGroup{}, fmt.Errorf("control character in path template %q", url)
		}
	}
	// A '%' that is not a two-hex-digit escape is malformed URL text:
	// the Java runtime's URI.create rejects the joined URL ("Invalid
	// meta" at formatUrl time) while TS fetch and Go pass it through
	// raw, so the same template worked on two clients and threw on
	// the third. Reject it at parse time; encode a literal '%' as %25.
	for i := 0; i < len(url); i++ {
		if url[i] == '%' && (i+2 >= len(url) || !isHexDigit(url[i+1]) || !isHexDigit(url[i+2])) {
			return SegmentGroup{}, fmt.Errorf("invalid percent-encoding in path template %q: encode a literal '%%' as %%25", url)
		}
	}
	if strings.Contains(url, "#") {
		return SegmentGroup{}, fmt.Errorf("fragment '#' is not allowed in path template %q: encode a literal '#' as %%23", url)
	}
	if err := checkBraces(url); err != nil {
		return SegmentGroup{}, err
	}
	parts := strings.SplitN(url, "?", 2)
	path := parts[0]
	query := ""
	if len(parts) == 2 {
		query = parts[1]
	} else if strings.Contains(path, "=") {
		path = ""
		// A query-only template may carry a leading root slash
		// ("/a={x}"); strip it so '/' cannot be swallowed into the
		// first segment key/value now that values allow '/'.
		query = strings.TrimPrefix(parts[0], "/")
	}

	// A backslash in the path portion is read as '/' by WHATWG URL
	// parsers (fetch) and normalized to '/' by servlet containers, so
	// a template carrying one (/a\\b/{v}) generates an endpoint that
	// can never match. Reject it in the path portion only: a literal
	// backslash in a query value (?next=a\\b) is percent-encoded by
	// clients and reaches the server intact. Encode a literal
	// backslash in the path as %5C.
	if strings.Contains(path, "\\") {
		return SegmentGroup{}, fmt.Errorf("backslash is not allowed in path template %q: encode a literal '\\' as %%5C", url)
	}

	// An empty segment ("//") in the path portion is invalid: the
	// Java runtime rejects it in isValidPath, so accepting it here let
	// TS/Go generate endpoints the Java client refuses at runtime with
	// a generic error. Reject at parse time like fragments; a "//" in
	// a literal query value (?u=https://a/b) stays legal.
	if path != "" && strings.HasPrefix(path, "/") && strings.Contains(path, "//") {
		return SegmentGroup{}, fmt.Errorf("empty segment '//' is not allowed in path template %q: collapse duplicate slashes", url)
	}

	if path != "" {
		loc := pathPattern.FindAllStringIndex(path, -1)
		index := 0
		for _, match := range loc {
			value := path[match[0]:match[1]]
			group.pathSegments = append(group.pathSegments, NewUrlSegment(path[index:match[0]], "", value))
			index = match[1]
		}
		group.suffix = path[index:]
	}

	if query != "" {
		submatches := queryPattern.FindAllStringSubmatch(query, -1)
		seenKeys := map[string]struct{}{}
		for _, m := range submatches {
			key := ""
			if len(m) > 1 {
				key = m[1]
			}
			value := ""
			if len(m) > 2 {
				value = m[2]
			}
			// Two segments under one key (?w={a}&w={b}) can never bind
			// server-side: the Java updateMessage reads one parameter
			// list per key, so the second accessor either throws as a
			// duplicate single-value parameter or receives the first
			// accessor's values. Reject at parse time like fragments.
			if key != "" {
				if _, dup := seenKeys[key]; dup {
					return SegmentGroup{}, fmt.Errorf("duplicate query key %q in path template %q", key, url)
				}
				seenKeys[key] = struct{}{}
			}
			segment := NewUrlSegment("", key, value)
			// A key-less literal ending in '=' (?q=) is an empty query
			// value: the TS client cannot render it (its query() drops
			// empty values and percent-encodes the '=' in a flag
			// segment), while Java/Go emit it verbatim. Reject it here
			// so every generator fails identically instead of only TS.
			if segment.Key() == "" && !segment.IsAccessor() && strings.HasSuffix(segment.Value(), "=") {
				return SegmentGroup{}, fmt.Errorf("invalid query segment %q in path template %q: trailing '=' with an empty value, use a flag segment without '=' (for example ?%s)", segment.Value(), url, strings.TrimSuffix(segment.Value(), "="))
			}
			// A placeholder embedded in a larger query value (?q=pre{v})
			// is not a whole-value accessor: every generator would emit
			// it as literal braces instead of substituting the field.
			// Path segments support embedded placeholders via prefix/
			// suffix, query segments have no such form, so reject it at
			// generation time like other malformed templates.
			if !segment.IsAccessor() && (strings.Contains(segment.Value(), "{") || strings.Contains(segment.Value(), "}")) {
				return SegmentGroup{}, fmt.Errorf("placeholder embedded in query value %q of %q: use a whole-value placeholder like ?q={field}", segment.Value(), url)
			}
			group.querySegments = append(group.querySegments, segment)
		}
	}

	// An accessor query segment looks its value up by query key (or by
	// accessor for keyless segments), while path variables are merged
	// into the same lookup map under their accessor names. A query key
	// equal to a path accessor (?id={q} beside /x/{id}) therefore reads
	// the path value into the query field server-side. Reject it.
	pathAccessors := map[string]struct{}{}
	for _, segment := range group.pathSegments {
		if segment.IsAccessor() {
			pathAccessors[segment.Value()] = struct{}{}
		}
	}
	for _, segment := range group.querySegments {
		if !segment.IsAccessor() {
			continue
		}
		lookup := segment.Key()
		if lookup == "" {
			lookup = segment.Value()
		}
		if _, collision := pathAccessors[lookup]; collision {
			return SegmentGroup{}, fmt.Errorf("query key %q collides with path variable %q in path template %q", lookup, lookup, url)
		}
	}

	group.segments = append(group.segments, group.pathSegments...)
	group.segments = append(group.segments, group.querySegments...)
	return group, nil
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// checkBraces rejects URLs with isolated { or } that form no valid placeholder.
func checkBraces(url string) error {
	cleaned := pathPattern.ReplaceAllString(url, "")
	if strings.Contains(cleaned, "{") || strings.Contains(cleaned, "}") {
		return fmt.Errorf("unbalanced braces in %q", url)
	}
	return nil
}

// IsEmpty reports whether the group has no segments.
func (g SegmentGroup) IsEmpty() bool {
	return len(g.pathSegments) == 0 && len(g.querySegments) == 0
}

// PathSegments returns path segments.
func (g SegmentGroup) PathSegments() []UrlSegment {
	return g.pathSegments
}

// QuerySegments returns query segments.
func (g SegmentGroup) QuerySegments() []UrlSegment {
	return g.querySegments
}

// Segments returns all segments.
func (g SegmentGroup) Segments() []UrlSegment {
	return g.segments
}

// Suffix returns the path suffix.
func (g SegmentGroup) Suffix() string {
	return g.suffix
}
