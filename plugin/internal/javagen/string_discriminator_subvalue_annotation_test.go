package javagen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/javagen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// A string discriminator carries the literal sub_value on the wire: the Go
// registry and the TypeScript fromAliases table both use the raw text.
// Resolving "Kind.A" as an enum member here emitted @WebpbSubValue("0") and
// @WebpbSubValue("A") instead, so Java never dispatched a request whose
// kind field held "Kind.A".
func TestJavaStringDiscriminatorSubValueKeepsLiteralWireValue(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: jMsgOpts(&webpb.OptMessageOpts{SubType: proto.String("kind")}),
		Field:   []*descriptorpb.FieldDescriptorProto{jStr8("kind", 1)},
	}
	sub := &descriptorpb.DescriptorProto{
		Name: proto.String("Sub"),
		Options: jMsgOpts(&webpb.OptMessageOpts{
			Extends:   proto.String("Base"),
			SubValues: []string{"Kind.A"},
		}),
	}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{base, sub}, []*descriptorpb.EnumDescriptorProto{jEnum("Kind", "A", "B")})
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	got := out["com/example/p/Sub.java"]
	if !strings.Contains(got, `@WebpbSubValue("Kind.A")`) {
		t.Fatalf("string discriminator must register the literal sub_value:\n%s", got)
	}
	if strings.Contains(got, `@WebpbSubValue("0")`) || strings.Contains(got, `@WebpbSubValue("A")`) {
		t.Fatalf("enum-member wire values must not be used for a string discriminator:\n%s", got)
	}
}

// A bare enum-member name is also a valid sub_value. With a string-valued
// discriminator the wire carries the member's explicit wire string, which
// is what the Go registry and the TS fromAliases table register.
func TestJavaEnumDiscriminatorBareSubValueUsesWireString(t *testing.T) {
	kind := jEnum("Kind", "A", "B")
	eo := &descriptorpb.EnumOptions{}
	proto.SetExtension(eo, webpb.E_EOpts, &webpb.EnumOpts{Opt: &webpb.OptEnumOpts{StringValue: proto.Bool(true)}})
	kind.Options = eo
	vo := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(vo, webpb.E_VOpts, &webpb.EnumValueOpts{Opt: &webpb.OptEnumValueOpts{Value: proto.String("a")}})
	kind.Value[0].Options = vo

	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: jMsgOpts(&webpb.OptMessageOpts{SubType: proto.String("kind")}),
		Field:   []*descriptorpb.FieldDescriptorProto{jField("kind", 1, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".p.Kind", nil)},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"A"}}),
	}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{base, sub}, []*descriptorpb.EnumDescriptorProto{kind})
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	got := out["com/example/p/Sub.java"]
	if !strings.Contains(got, `@WebpbSubValue("a")`) {
		t.Fatalf("bare enum member must register its wire string:\n%s", got)
	}
}
