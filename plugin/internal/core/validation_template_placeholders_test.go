package core_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/proto"
)

// A typo'd placeholder in a user validation template used to be
// silently dropped by renderTemplate's missing-param cleanup, turning
// `@Pattern(regexp = {{bogus}})` into an uncompilable `@Pattern()`.
// Unknown or unbalanced placeholders must fail at generation time.
func TestValidationTemplateUnknownPlaceholderRejected(t *testing.T) {
	java := &webpb.JavaValidationMapping{
		PatternTemplate: proto.String("@Pattern(regexp = {{bogus}})"),
	}
	if err := core.ValidateJavaValidationMapping(java); err == nil || !strings.Contains(err.Error(), "bogus") {
		t.Fatalf("java bogus placeholder must be rejected, got %v", err)
	}
	java.SizeTemplate = proto.String("@Size(min = {{min}}, max = {{bogus}})")
	if err := core.ValidateJavaValidationMapping(java); err == nil {
		t.Fatal("java size bogus placeholder must be rejected")
	}
	// Allowed placeholders per template stay accepted.
	ok := &webpb.JavaValidationMapping{
		SizeTemplate:    proto.String("@Size(min = {{min}}, max = {{max}})"),
		PatternTemplate: proto.String("@Pattern(regexp = \"{{value}}\", flags = {{flags}})"),
		MinTemplate:     proto.String("@Min({{value}})"),
	}
	if err := core.ValidateJavaValidationMapping(ok); err != nil {
		t.Fatalf("valid java templates rejected: %v", err)
	}
	// Unbalanced braces are rejected too.
	bad := &webpb.TsValidationMapping{MinTemplate: proto.String("@Min({{value}})")}
	bad.MinTemplate = proto.String("@Min({{value})")
	if err := core.ValidateTsValidationMapping(bad); err == nil {
		t.Fatal("ts unbalanced placeholder must be rejected")
	}
	tsBad := &webpb.TsValidationMapping{PatternTemplate: proto.String("@Matches(/{{valeu}}/{{flags}})")}
	if err := core.ValidateTsValidationMapping(tsBad); err == nil {
		t.Fatal("ts typo placeholder must be rejected")
	}
	goBad := &webpb.GoValidationMapping{PatternTemplate: proto.String("regex={{bogus}}")}
	if err := core.ValidateGoValidationMapping(goBad); err == nil {
		t.Fatal("go bogus placeholder must be rejected")
	}
	goOK := &webpb.GoValidationMapping{RequiredTemplate: proto.String("required"), PatternTemplate: proto.String("regex={{value}}")}
	if err := core.ValidateGoValidationMapping(goOK); err != nil {
		t.Fatalf("valid go templates rejected: %v", err)
	}
}
