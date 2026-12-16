package core_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Java and RE2 accept bare inline flag directives ((?i), (?im-s))
// and modifiers like x/U, but no JavaScript regex parser accepts the
// bare form at all, and (?x:...)/(?U:...) are equally invalid there.
// The TS generator would emit such a pattern as a regex literal no
// JS engine can parse, so shared validation rejects it (like the
// Go-style named groups) and pattern_flags remains the portable
// spelling. The (?i:...) group form with i/m/s modifiers is valid
// JavaScript (ES2025) and stays accepted.
func TestValidationRejectsInlineRegexFlagsNotPortableToJS(t *testing.T) {
	str := descriptorpb.FieldDescriptorProto_TYPE_STRING
	opt := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
	rejected := []string{
		"(?i)^[a-z]+$",
		"(?im)^a+$",
		"(?i-m)a",
		"(?x: a b)",
		"(?U:a)",
		"(?i)(?-i:a)",
	}
	for _, pattern := range rejected {
		v := &webpb.FieldValidation{Pattern: proto.String(pattern)}
		field := coreField(t, str, opt, valid(v))
		if err := core.ValidateFieldValidation(field, v); err == nil {
			t.Errorf("pattern %q must be rejected", pattern)
		}
	}
	accepted := []string{
		"(?i:^a+$)",
		"(?i-m:a)",
		"(?s:.)",
		"(?:a)",
		"(?<name>a)",
		"[(?i)]",
		"\\(\\?i\\)",
		"^(?=.*[A-Z]).+$",
	}
	for _, pattern := range accepted {
		v := &webpb.FieldValidation{Pattern: proto.String(pattern)}
		field := coreField(t, str, opt, valid(v))
		if err := core.ValidateFieldValidation(field, v); err != nil {
			t.Errorf("pattern %q must stay accepted: %v", pattern, err)
		}
	}
}
