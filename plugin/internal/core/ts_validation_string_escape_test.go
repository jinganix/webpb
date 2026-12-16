package core_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/proto"
)

// strconv.Quote emits \a for the bell character; JavaScript reads \a as
// a plain "a", so a validation pattern containing a bell would be
// silently rewritten in the TS validation object. The TS string quoter
// must emit JS-valid escapes (\u0007) that round-trip the exact value.
func TestTsValidationPatternStringEscapesBellChar(t *testing.T) {
	valid := validOf(func(v *webpb.FieldValidation) {
		v.Pattern = proto.String("a\ab\\d")
	})
	got := core.FormatTsValidationRule(core.TsValidationRule(valid))
	if !strings.Contains(got, `"a\u0007b\\d"`) {
		t.Fatalf("bell char must render as \\u0007 in TS string, got: %s", got)
	}
	if strings.Contains(got, `\a`) && !strings.Contains(got, `\\a`) {
		t.Fatalf("rendered TS must not contain the JS-invalid \\a escape: %s", got)
	}
}
