package javagen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/javagen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// For a string-valued discriminator enum the wire value is what alias
// data carries. Java used to register the number and member name, which
// no wire payload can match (Go/TS register the wire value).
func TestStringValuedEnumSubValueAnnotationUsesWireValue(t *testing.T) {
	enumOpts := &descriptorpb.EnumOptions{}
	proto.SetExtension(enumOpts, webpb.E_EOpts, &webpb.EnumOpts{Opt: &webpb.OptEnumOpts{StringValue: proto.Bool(true)}})
	valueOpts := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(valueOpts, webpb.E_VOpts, &webpb.EnumValueOpts{Opt: &webpb.OptEnumValueOpts{Value: proto.String("wire-a")}})
	kind := &descriptorpb.EnumDescriptorProto{
		Name:    proto.String("Kind"),
		Options: enumOpts,
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("A"), Number: proto.Int32(0), Options: valueOpts},
		},
	}
	base := &descriptorpb.DescriptorProto{
		Name: proto.String("Base"),
		Options: func() *descriptorpb.MessageOptions {
			o := &descriptorpb.MessageOptions{}
			proto.SetExtension(o, webpb.E_MOpts, &webpb.MessageOpts{Opt: &webpb.OptMessageOpts{SubType: proto.String("kind")}})
			return o
		}(),
		Field: []*descriptorpb.FieldDescriptorProto{{
			Name:     proto.String("kind"),
			Number:   proto.Int32(1),
			Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:     descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(),
			TypeName: proto.String(".test.x.Kind"),
		}},
	}
	sub := &descriptorpb.DescriptorProto{
		Name: proto.String("Sub"),
		Options: func() *descriptorpb.MessageOptions {
			o := &descriptorpb.MessageOptions{}
			proto.SetExtension(o, webpb.E_MOpts, &webpb.MessageOpts{Opt: &webpb.OptMessageOpts{
				Extends:   proto.String("Base"),
				SubValues: []string{"Kind.A"},
			}})
			return o
		}(),
		Field: []*descriptorpb.FieldDescriptorProto{{
			Name:   proto.String("v"),
			Number: proto.Int32(1),
			Label:  descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:   descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(),
		}},
	}
	fd, err := protodesc.FileOptions{AllowUnresolvable: true}.New(&descriptorpb.FileDescriptorProto{
		Name:        proto.String("t.proto"),
		Package:     proto.String("test.x"),
		Syntax:      proto.String("proto2"),
		Options:     &descriptorpb.FileOptions{JavaPackage: proto.String("test.x")},
		MessageType: []*descriptorpb.DescriptorProto{base, sub},
		EnumType:    []*descriptorpb.EnumDescriptorProto{kind},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	g, err := javagen.NewMessageGenerator(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("msggen: %v", err)
	}
	out, err := g.Generate(fd.Messages().Get(1))
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !strings.Contains(out, `@WebpbSubValue("wire-a")`) {
		t.Fatalf("wire value must be registered:\n%s", out)
	}
	for _, wrong := range []string{`@WebpbSubValue("0")`, `@WebpbSubValue("A")`} {
		if strings.Contains(out, wrong) {
			t.Fatalf("numeric/name form %s cannot match string wire data:\n%s", wrong, out)
		}
	}
}
