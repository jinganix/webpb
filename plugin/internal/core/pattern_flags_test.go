package core_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/proto"
)

func TestJavaCombinedPatternFlagsExpandPerLetter(t *testing.T) {
	_, field := loadTestField(t, "PrimitiveTypes", "uint32_field")
	mapping := &webpb.JavaValidationMapping{PatternTemplate: proto.String(core.DefaultJavaPatternTemplate)}
	valid := validOf(func(v *webpb.FieldValidation) {
		v.Pattern = proto.String("^x$")
		v.PatternFlags = proto.String("im")
	})
	got := core.RenderJavaFieldValidation(field, valid, mapping)
	t.Logf("java im: %v", got)
	if len(got) != 1 || !strings.Contains(got[0], "CASE_INSENSITIVE") || !strings.Contains(got[0], "MULTILINE") {
		t.Fatalf("combined flags im must expand per-letter, got %v", got)
	}
}

func TestJavaGlobalPatternFlagDropped(t *testing.T) {
	_, field := loadTestField(t, "PrimitiveTypes", "uint32_field")
	mapping := &webpb.JavaValidationMapping{PatternTemplate: proto.String(core.DefaultJavaPatternTemplate)}
	valid := validOf(func(v *webpb.FieldValidation) {
		v.Pattern = proto.String("^x$")
		v.PatternFlags = proto.String("gi")
	})
	got := core.RenderJavaFieldValidation(field, valid, mapping)
	t.Logf("java gi: %v", got)
	for _, s := range got {
		if strings.Contains(s, "Pattern.Flag.G") && !strings.Contains(s, "Pattern.Flag.GLOBAL") {
			t.Fatalf("JS global flag g has no Java equivalent, got %v", got)
		}
	}
}

func TestTsGlobalAndStickyPatternFlagsDropped(t *testing.T) {
	_, field := loadTestField(t, "PrimitiveTypes", "uint32_field")
	fd, _ := loadTestField(t, "PrimitiveTypes", "uint32_field")
	mapping := core.ResolveTsValidationMapping(fd)
	for flags, want := range map[string]string{
		"gi": `@Matches(/^x$/i)`,
		"y":  `@Matches(/^x$/)`,
		"gy": `@Matches(/^x$/)`,
	} {
		valid := validOf(func(v *webpb.FieldValidation) {
			v.Pattern = proto.String("^x$")
			v.PatternFlags = proto.String(flags)
		})
		got := core.RenderTsFieldValidation(field, valid, mapping)
		if len(got) != 1 || got[0] != want {
			t.Fatalf("flags %q: got %v, want [%s]", flags, got, want)
		}
		if rule := core.FormatTsValidationRule(core.TsValidationRule(valid)); strings.Contains(rule, "patternFlags") && (flags == "y" || flags == "gy") {
			t.Fatalf("flags %q must not survive into the validation object: %s", flags, rule)
		}
	}
}

func TestTsPatternSlashEscaped(t *testing.T) {
	_, field := loadTestField(t, "PrimitiveTypes", "uint32_field")
	fd, _ := loadTestField(t, "PrimitiveTypes", "uint32_field")
	mapping := core.ResolveTsValidationMapping(fd)
	valid := validOf(func(v *webpb.FieldValidation) {
		v.Pattern = proto.String("^/api/.*$")
	})
	got := core.RenderTsFieldValidation(field, valid, mapping)
	t.Logf("ts slash: %v", got)
	if len(got) != 1 || got[0] != `@Matches(/^\/api\/.*$/)` {
		t.Fatalf("ts pattern slashes must be escaped, got %v", got)
	}
}

func TestGoPatternFlagsBecomeInlineGroup(t *testing.T) {
	_, field := loadTestField(t, "PostRequest", "body")
	mapping := &webpb.GoValidationMapping{PatternTemplate: proto.String("regex={{value}}")}
	valid := validOf(func(v *webpb.FieldValidation) {
		v.Pattern = proto.String("^x$")
		v.PatternFlags = proto.String("gi")
	})
	got := core.RenderGoValidateTag(field, valid, mapping)
	if got != "regex=(?i)^x$" {
		t.Fatalf("Go tag must carry flags as an inline group (g dropped), got %q", got)
	}
	valid2 := validOf(func(v *webpb.FieldValidation) {
		v.Pattern = proto.String("^x$")
		v.PatternFlags = proto.String("MULTILINE")
	})
	got2 := core.RenderGoValidateTag(field, valid2, mapping)
	if got2 != "regex=(?m)^x$" {
		t.Fatalf("Java long flag name must map to its RE2 letter, got %q", got2)
	}
}

func TestLookaheadPatternPassesSharedValidation(t *testing.T) {
	_, field := loadTestField(t, "PostRequest", "body")
	valid := validOf(func(v *webpb.FieldValidation) {
		v.Pattern = proto.String("^(?=.*[A-Z]).+$")
	})
	if err := core.ValidateFieldValidation(field, valid); err != nil {
		t.Fatalf("lookahead pattern valid in Java/JS must pass shared validation: %v", err)
	}
}

func TestNamedBackreferencePatternPassesSharedValidation(t *testing.T) {
	_, field := loadTestField(t, "PostRequest", "body")
	valid := validOf(func(v *webpb.FieldValidation) {
		v.Pattern = proto.String("(?<n>a)\\k<n>")
	})
	if err := core.ValidateFieldValidation(field, valid); err != nil {
		t.Fatalf("named backreference valid in Java/JS must pass shared validation: %v", err)
	}
	if !core.GoRegexpUnsupported(`(?<n>a)\k<n>`) {
		t.Fatal("RE2 must reject named backreference for the Go-side check")
	}
}

func TestTsNumberPreservesBigIntLiteral(t *testing.T) {
	got := core.FormatTsValidationRule(core.TsValidationRule(validOf(func(v *webpb.FieldValidation) {
		v.Min = proto.String("9007199254740993")
	})))
	t.Logf("ts number: %s", got)
	if !strings.Contains(got, "9007199254740993") {
		t.Fatalf("big int bound must not be rounded, got %s", got)
	}
}
