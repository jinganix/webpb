package core_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/proto"
)

// Integral validation bounds are proto strings and may carry leading
// zeros ("010", "08"). Java reads a leading-zero integer literal as
// octal ("08" does not compile, "010" is 8) and TS rejects leading-zero
// literals outright, so every renderer must splice a canonical decimal
// bound even though the accepts-as-decimal validator passes them.
func TestLeadingZeroNumericBoundsRenderCanonically(t *testing.T) {
	fd, intField := loadTestField(t, "PrimitiveTypes", "uint32_field")
	_, floatField := loadTestField(t, "PrimitiveTypes", "float_field")
	valid := validOf(func(v *webpb.FieldValidation) {
		v.Min = proto.String("010")
		v.Max = proto.String("018")
	})
	if err := core.ValidateFieldValidation(intField, valid); err != nil {
		t.Fatalf("leading-zero decimal bounds should validate: %v", err)
	}
	java := strings.Join(core.RenderJavaFieldValidation(intField, valid, core.ResolveJavaValidationMapping(fd)), " ")
	if !strings.Contains(java, "@Min(10)") || !strings.Contains(java, "@Max(18)") {
		t.Fatalf("java bounds must be canonical decimal, got: %s", java)
	}
	ts := strings.Join(core.RenderTsFieldValidation(intField, valid, core.ResolveTsValidationMapping(fd)), " ")
	if !strings.Contains(ts, "@Min(10)") || !strings.Contains(ts, "@Max(18)") {
		t.Fatalf("ts decorator bounds must be canonical decimal, got: %s", ts)
	}
	goTag := core.RenderGoValidateTag(intField, valid, core.ResolveGoValidationMapping(fd))
	if goTag != "gte=10,lte=18" {
		t.Fatalf("go tag bounds must be canonical decimal, got: %s", goTag)
	}

	floatValid := validOf(func(v *webpb.FieldValidation) {
		v.Min = proto.String("010.50")
		v.Max = proto.String("01e3")
	})
	if err := core.ValidateFieldValidation(floatField, floatValid); err != nil {
		t.Fatalf("leading-zero float bounds should validate: %v", err)
	}
	tsFloat := strings.Join(core.RenderTsFieldValidation(floatField, floatValid, core.ResolveTsValidationMapping(fd)), " ")
	if !strings.Contains(tsFloat, "@Min(10.5)") || !strings.Contains(tsFloat, "@Max(1000)") {
		t.Fatalf("ts float decorator bounds must be valid JS literals, got: %s", tsFloat)
	}
	// Java float bounds go to the string-valued Decimal templates, where
	// BigDecimal parses the descriptor text itself; it stays verbatim.
	javaFloat := strings.Join(core.RenderJavaFieldValidation(floatField, floatValid, core.ResolveJavaValidationMapping(fd)), " ")
	if !strings.Contains(javaFloat, `@DecimalMin(value = "010.50")`) {
		t.Fatalf("java decimal bounds must stay verbatim, got: %s", javaFloat)
	}
}
