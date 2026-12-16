package core_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/proto"
)

// Patterns that Go's RE2 accepts (so the shared compile check passes) but
// that a Java Pattern rejects or a JavaScript regex reads with different
// meaning. The TS generator splices the pattern into a regex literal and
// the Java generator into @Pattern, so each of these reached generated
// code that either failed to parse or silently matched the wrong text.
func TestNonPortableRegexpFeaturesRejected(t *testing.T) {
	_, field := loadTestField(t, "PostRequest", "body")
	cases := []struct {
		name    string
		pattern string
		flags   string
	}{
		{"digit-start group name", `(?<1a>x)`, ""},
		{"underscore group name", `(?<a_b>x)`, ""},
		{"duplicate group name", `(?<n>a)(?<n>b)`, ""},
		{"undefined named backref", `(?<n>a)\k<m>`, ""},
		{"forward named backref", `\k<n>(?<n>a)`, ""},
		{"unicode property without u flag", `\p{Lu}+`, ""},
		{"unicode property script name", `\p{Greek}+`, "u"},
		{"single-letter unicode property", `\pL+`, "u"},
		{"negated unicode property without u", `\P{Lu}`, ""},
		{"literal quote", `\Qa+b\E`, ""},
		{"text begin anchor", `\Aabc`, ""},
		{"text end anchor", `abc\z`, ""},
		{"hex brace escape", `\x{41}`, ""},
		{"open-ended quantifier head", `a{,3}`, ""},
		{"empty quantifier braces", `a{}`, ""},
		{"letter quantifier braces", `a{b}`, ""},
		{"unterminated quantifier", `a{1,2`, ""},
		{"quantifier braces at start", `{a}x`, ""},
		{"boundary brace assertion", `\b{start}a`, ""},
		{"bad construct right after property", `\p{Lu}\pL`, "u"},
		{"bad construct right after backref", `(?<n>a)\k<n>\x{41}`, ""},
		{"bell escape", `\a`, ""},
		{"bell escape in class", `[\a]`, ""},
		{"bare nul escape", `\0`, ""},
		{"nul escape with 8", `\08`, ""},
		{"octal escape under u flag", `\07`, "u"},
		{"backref to missing group", `(a)\2`, ""},
		{"backref with no groups", `\1`, ""},
		{"backref eight with no groups", `\8`, ""},
		{"POSIX alpha class", `[[:alpha:]]`, ""},
		{"negated POSIX digit class", `[[:^digit:]]`, ""},
		{"POSIX class mid-pattern", `x[[:space:]]y`, ""},
		{"nested character class", `[[a]]`, ""},
		{"nested class union operand", `[a[b]]`, ""},
		{"literal bracket class", `[[]`, ""},
		{"class intersection ampersands", `[a&&b]`, ""},
		{"class intersection with negation", `[a-z&&[^aeiou]]`, ""},
		{"leading literal closing bracket", `[]a]`, ""},
		{"leading literal closing bracket negated", `[^]a]`, ""},
		{"repeated inline flag", `(?ii:a)`, ""},
		{"flag repeated across dash", `(?i-i:a)`, ""},
		{"identity escape ampersand under u", `\&x`, "u"},
		{"identity escape in class under u", `[\&]`, "u"},
		{"identity escape colon under u", `\:`, "u"},
		{"escaped hyphen outside class under u", `a\-b`, "u"},
		{"u and v flags combined", `x`, "uv"},
		{"u and v flags combined separate", `x`, "u,v"},
		{"lookaround bypass long unicode escape", `(?=a)\U0001F600`, ""},
		{"lookaround bypass horizontal whitespace class", `(?=a)\h`, ""},
		{"lookaround bypass negated horizontal whitespace", `(?=a)\H`, ""},
		{"lookaround bypass escape character", `(?=a)\e`, ""},
		{"lookaround bypass linebreak escape", `(?=a)\R`, ""},
		{"lookaround bypass grapheme escape", `(?=a)\X`, ""},
		{"lookaround bypass not-newline class", `(?=a)\N`, ""},
		{"lookaround bypass single byte escape", `(?=a)\C`, ""},
		{"lookaround bypass lowercase letter escape", `(?=a)\l`, ""},
		{"lookaround bypass malformed unicode escape", `(?=a)\u{41}`, "u"},
		{"lookaround bypass malformed hex escape", `(?=a)\xZZ`, ""},
		{"lookaround bypass quote-style named backref", `(?=a)\k'n'`, ""},
		{"lookaround bypass atomic group", `(?=a)(?>b)`, ""},
		{"lookaround bypass possessive quantifier", `(?=a)b++`, ""},
		{"lookaround bypass possessive counted quantifier", `(?=a)b{2}+`, ""},
		{"lookaround bypass lazy possessive quantifier", `(?=a)b+?+`, ""},
		{"digit escape in class", `[\101]`, ""},
		{"digit escape in class under u", `[\101]`, "u"},
		{"single digit escape in class under u", `[\1]`, "u"},
		{"lookaround bypass digit escape in class", `(?=a)[\8]`, ""},
		{"ambiguous octal backreference", `(a)\101`, ""},
		{"boundary escape in class", `[\b]`, ""},
		{"lookaround bypass boundary escape in class", `(?=a)[\b]`, ""},
		{"anchor escape in class after lookaround", `(?=a)[\A]`, ""},
		{"malformed control escape after lookaround", `(?=a)\c1`, ""},
		{"unbounded group in lookbehind", `(?<=(ab)+)c`, ""},
		{"unbounded star group in lookbehind", `(?<=(ab)*)c`, ""},
		{"open counted group in lookbehind", `(?<=(ab){2,})c`, ""},
		{"noncapturing unbounded group in lookbehind", `(?<=(?:a|bc)+)d`, ""},
		{"nested unbounded group in lookbehind", `(?<=((ab)+)c)d`, ""},
		{"quantified positive lookbehind", `(?<=a)+b`, ""},
		{"quantified negative lookbehind counted", `(?<!a){2}b`, ""},
		{"quantified lookbehind star", `(?<=a)*b`, ""},
	}
	for _, tc := range cases {
		valid := validOf(func(v *webpb.FieldValidation) {
			v.Pattern = proto.String(tc.pattern)
			v.PatternFlags = proto.String(tc.flags)
		})
		if err := core.ValidateFieldValidation(field, valid); err == nil {
			t.Errorf("%s (%q flags=%q): must be rejected as non-portable, got nil", tc.name, tc.pattern, tc.flags)
		}
	}
}

func TestPortableRegexpFeaturesAccepted(t *testing.T) {
	_, field := loadTestField(t, "PostRequest", "body")
	cases := []struct {
		name    string
		pattern string
		flags   string
	}{
		{"letter group name", `(?<n1>a)\k<n1>`, ""},
		{"escaped letters are literals", `\\p\{Lu\}|\\A|\\Q|\\x\{41}`, ""},
		{"braces inside class are literals", `[{,3}x]`, ""},
		{"unicode property categories with u", `\p{Lu}\p{L}\p{Nd}`, "u"},
		{"unicode property in class with u", `[\p{Lu}]`, "u"},
		{"hex pair escape", `\x41`, ""},
		{"well-formed counted closures", `a{2}b{2,}c{1,3}`, ""},
		{"escaped brace is literal", `a\{b\}`, ""},
		{"good constructs back to back", `(?<n>a)\k<n>\p{Lu}`, "u"},
		{"octal escapes without u", `\07\012`, ""},
		{"backref to existing groups", `(a)(b)\2\1`, ""},
		{"escaped bell letter is literal", `\\a`, ""},
		{"escaped bracket in class is literal", `[\[]`, ""},
		{"escaped closing bracket in class", `[\]a]`, ""},
		{"single ampersand in class", `[a&b]`, ""},
		{"escaped ampersand pair in class", `[\&&]`, ""},
		{"single-bracket POSIX text is literal chars", `[:alpha:]`, ""},
		{"negative inline flag group", `(?-i:a)`, ""},
		{"mixed inline flag group", `(?i-m:a)`, ""},
		{"identity escape ampersand without u", `\&x`, ""},
		{"escaped hyphen in class under u", `[\-]`, "u"},
		{"escaped slash under u", `a\/b`, "u"},
		{"group quantified again", `(a+)+b`, ""},
		{"lazy quantifiers", `a+?b??c{1,3}?`, ""},
		{"lookaround with control escape", `(?=a)\cA`, ""},
		{"single char unbounded in lookbehind", `(?<=a+)b`, ""},
		{"bounded group in lookbehind", `(?<=(ab){2})c`, ""},
		{"optional group in lookbehind", `(?<=(ab)?)c`, ""},
		{"group wrapping lookbehind quantified", `((?<=a))+b`, ""},
		{"unicode property with v flag", `\p{Lu}+`, "v"},
		{"hex fixed escapes", `\x41\x42`, ""},
	}
	for _, tc := range cases {
		valid := validOf(func(v *webpb.FieldValidation) {
			v.Pattern = proto.String(tc.pattern)
			v.PatternFlags = proto.String(tc.flags)
		})
		if err := core.ValidateFieldValidation(field, valid); err != nil {
			t.Errorf("%s (%q flags=%q): must pass shared validation: %v", tc.name, tc.pattern, tc.flags, err)
		}
	}
}
