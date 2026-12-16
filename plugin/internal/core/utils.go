package core

import (
	"net/url"
	"strings"
)

// Normalize normalizes a request path. Only the portion before the
// first '?' is trimmed: a trailing '/' in the query (a literal value
// like ?next=/home/) is data, not a path separator, and trimming it
// silently rewrote the value every generator emitted.
func Normalize(path string) string {
	if path == "" {
		return path
	}
	head, tail, hasQuery := strings.Cut(path, "?")
	normalized := head
	if u, err := url.Parse(head); err == nil && u.Scheme != "" {
		normalized = strings.TrimRight(head, "/")
	} else if tmp := strings.TrimLeft(head, "/"); tmp == "" {
		normalized = "/"
	} else {
		normalized = "/" + strings.TrimRight(tmp, "/")
	}
	if hasQuery {
		return normalized + "?" + tail
	}
	return normalized
}

// ToBase52 converts a number to a base-52 string.
func ToBase52(num int) string {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var sb strings.Builder
	for num > 0 || sb.Len() == 0 {
		remainder := num % len(chars)
		sb.WriteByte(chars[remainder])
		num /= len(chars)
	}
	runes := []rune(sb.String())
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes)
}

// Capitalize capitalizes the first rune of s.
func Capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
