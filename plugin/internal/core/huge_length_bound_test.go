package core_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Java's @Size(min/max) elements are int, so a min_len/max_len above
// math.MaxInt32 rendered as a bare literal javac rejects ("integer
// number too large"): the Java generator emitted uncompilable code
// for an otherwise accepted constraint. Reject the bound in the
// shared validation like the pattern counted-repetition range check.
func TestValidationRejectsHugeLengthBounds(t *testing.T) {
	str := descriptorpb.FieldDescriptorProto_TYPE_STRING
	opt := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
	for _, v := range []*webpb.FieldValidation{
		{MinLen: proto.Int64(2147483648)},
		{MaxLen: proto.Int64(3000000000)},
		{MinLen: proto.Int64(9223372036854775807)},
	} {
		field := coreField(t, str, opt, valid(v))
		if err := core.ValidateFieldValidation(field, v); err == nil {
			t.Fatalf("length bound %+v above int32 range must be rejected", v)
		}
	}
	field := coreField(t, str, opt, valid(&webpb.FieldValidation{MinLen: proto.Int64(2147483647)}))
	if err := core.ValidateFieldValidation(field, &webpb.FieldValidation{MinLen: proto.Int64(2147483647)}); err != nil {
		t.Fatalf("boundary length bound must be accepted: %v", err)
	}
}
