package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// A base whose discriminator is a plain string carries the literal
// sub_value on the wire (the Go registry and Java @WebpbSubValue both use
// it). Resolving the value as an enum member made fromAlias look up the
// member's number instead, so alias-form data never dispatched to the
// subtype.
func TestStringDiscriminatorRegistersLiteralSubValues(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsFor(&webpb.OptMessageOpts{SubType: proto.String("kind")}),
		Field: []*descriptorpb.FieldDescriptorProto{{
			Name:   proto.String("kind"),
			Number: proto.Int32(1),
			Label:  descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:   descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
		}},
	}
	sub := &descriptorpb.DescriptorProto{
		Name: proto.String("Sub"),
		Options: msgOptsFor(&webpb.OptMessageOpts{
			Extends:   proto.String("p.Base"),
			SubValues: []string{"Kind.A"},
		}),
		Field: []*descriptorpb.FieldDescriptorProto{{
			Name:   proto.String("v"),
			Number: proto.Int32(1),
			Label:  descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:   descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(),
		}},
	}
	kind := &descriptorpb.EnumDescriptorProto{
		Name: proto.String("Kind"),
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("A"), Number: proto.Int32(0)},
			{Name: proto.String("B"), Number: proto.Int32(1)},
		},
	}
	fd, err := protodescNewFile("strdisc.proto", "p", []*descriptorpb.DescriptorProto{base, sub}, []*descriptorpb.EnumDescriptorProto{kind})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	files, err := (&tsgen.FromAliasGenerator{}).Generate(tsgen.NewGeneratorContext(all, all))
	if err != nil {
		t.Fatalf("generate from aliases: %v", err)
	}
	content := files["BaseFromAlias.ts"]
	if !strings.Contains(content, `fromAliases["Kind.A"]`) {
		t.Fatalf("literal sub_value key must be registered:\n%s", content)
	}
	if strings.Contains(content, "fromAliases[p.Kind.A]") {
		t.Fatalf("enum member expression must not be used for a string discriminator:\n%s", content)
	}
}
