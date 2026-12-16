package tsgen_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Omitted fields are still declared on TS classes, so a subclass
// field reusing a parent's omitted name with a different type made
// the generated interface/class redeclaration incompatible
// (TS2430/TS2416). Same-type redeclaration is compatible and stays.
func TestTsOmittedInheritedNameWithDifferentTypeRejected(t *testing.T) {
	omittedSecret := fieldOpts(tsStrField("secret", 1, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Omitted: proto.Bool(true)}})
	base := &descriptorpb.DescriptorProto{Name: proto.String("Base"), Field: []*descriptorpb.FieldDescriptorProto{omittedSecret}}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base")}),
		Field:   []*descriptorpb.FieldDescriptorProto{{
			Name: proto.String("secret"), Number: proto.Int32(2),
			Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:  descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(),
		}},
	}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{base, sub}, nil)
	all := []protoreflect.FileDescriptor{fd}
	if _, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd); err == nil {
		t.Fatalf("subclass field reusing omitted name with a different type must be rejected")
	}
}

func TestTsOmittedInheritedNameWithSameTypeAllowed(t *testing.T) {
	omittedSecret := fieldOpts(tsStrField("secret", 1, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Omitted: proto.Bool(true)}})
	base := &descriptorpb.DescriptorProto{Name: proto.String("Base"), Field: []*descriptorpb.FieldDescriptorProto{omittedSecret}}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base")}),
		Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("secret", 2, "")},
	}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{base, sub}, nil)
	all := []protoreflect.FileDescriptor{fd}
	if _, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd); err != nil {
		t.Fatalf("same-type redeclaration of omitted name must generate: %v", err)
	}
}
