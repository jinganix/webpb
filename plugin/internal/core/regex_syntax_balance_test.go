package core_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/proto"
)

// A lookahead or backreference elsewhere in the pattern makes the
// shared validation skip Go's RE2 compile check (RE2 rejects those
// features, Java/JavaScript accept them). Syntax errors that are
// invalid in every engine therefore used to slip through: the TS
// generator emitted regex literals no JS parser can read
// (@Matches(/(?=a)b{3,2}/) is a SyntaxError) and the Java generator
// emitted @Pattern values that throw PatternSyntaxException when the
// validator initializes. The \v escape additionally diverges: Java
// reads it as a vertical-whitespace class (including newline) while
// JavaScript and RE2 read the single vertical-tab character.
func TestRegexpSyntaxErrorsWithLookaheadBypassRejected(t *testing.T) {
	_, field := loadTestField(t, "PostRequest", "body")
	cases := []struct {
		name    string
		pattern string
	}{
		{"reversed counted repetition", `(?=a)b{3,2}`},
		{"reversed counted repetition lazy", `(?=a)b{3,2}?`},
		{"count above Java int range", `(?=a)b{2147483648}`},
		{"unclosed group", `(?=a)(`},
		{"unmatched closing paren", `(?=a)b)`},
		{"unclosed character class", `(?=a)[ab`},
		{"dangling star after alternation", `(?=a)|*`},
		{"dangling star at start via group", `(?=a)(|*)`},
		{"quantified caret anchor", `(?=a)^*`},
		{"quantified dollar anchor", `(?=a)$+`},
		{"quantified word boundary", `(?=a)\b*`},
		{"dangling counted repetition", `(?=a)|{2}b`},
		{"trailing backslash", `(?=a)\`},
		{"reversed class range", `(?=a)[z-a]`},
		{"class range to class escape", `(?=a)[a-\d]`},
		{"class range from class escape", `(?=a)[\d-z]`},
		{"vertical tab escape", `\v`},
		{"vertical tab escape in text", `a\vb`},
		{"vertical tab escape in class", `[\v]`},
		{"vertical tab escape after lookahead", `(?=a)\v`},
	}
	for _, tc := range cases {
		valid := validOf(func(v *webpb.FieldValidation) {
			v.Pattern = proto.String(tc.pattern)
		})
		if err := core.ValidateFieldValidation(field, valid); err == nil {
			t.Errorf("%s (%q): must be rejected, got nil", tc.name, tc.pattern)
		}
	}
}

func TestRegexpSyntaxBalancedFormsAccepted(t *testing.T) {
	_, field := loadTestField(t, "PostRequest", "body")
	cases := []struct {
		name    string
		pattern string
	}{
		{"quantified group containing anchor", `(?:^)*a`},
		{"quantified lookahead group", `(?=a)*a`},
		{"class range then literal hyphen", `[a-z-0]x`},
		{"hyphen endpoint range", `[\--0]x`},
		{"trailing hyphen in class", `[a-]x`},
		{"leading hyphen in class", `[-a]x`},
		{"large but legal counted repetition", `(?=a)b{100000}`},
		{"equal counted repetition bounds", `a{2,2}`},
		{"empty alternative group quantified", `(?:a|)*b`},
		{"alternation of quantified atoms", `a|b*|c{1,2}?`},
		{"escaped closing paren is literal", `a\)b`},
		{"parens inside class are literals", `[(]x[)]`},
	}
	for _, tc := range cases {
		valid := validOf(func(v *webpb.FieldValidation) {
			v.Pattern = proto.String(tc.pattern)
		})
		if err := core.ValidateFieldValidation(field, valid); err != nil {
			t.Errorf("%s (%q): must pass shared validation: %v", tc.name, tc.pattern, err)
		}
	}
}
