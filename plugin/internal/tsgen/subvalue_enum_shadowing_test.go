package tsgen_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestTsSubValueEnumShadowed(t *testing.T) {
	topKind := &descriptorpb.EnumDescriptorProto{Name: proto.String("Kind"), Value: []*descriptorpb.EnumValueDescriptorProto{
		{Name: proto.String("TOP_A"), Number: proto.Int32(0)},
	}}
	nestedKind := &descriptorpb.EnumDescriptorProto{Name: proto.String("Kind"), Value: []*descriptorpb.EnumValueDescriptorProto{
		{Name: proto.String("NESTED_A"), Number: proto.Int32(0)},
	}}
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsFor(&webpb.OptMessageOpts{SubType: proto.String("kind")}),
		Field: []*descriptorpb.FieldDescriptorProto{{
			Name: proto.String("kind"), Number: proto.Int32(1),
			Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:  descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(), TypeName: proto.String(".p.Kind"),
		}},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"TOP_A"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{sub}, EnumType: []*descriptorpb.EnumDescriptorProto{nestedKind}}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{base, outer}, EnumType: []*descriptorpb.EnumDescriptorProto{topKind},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err == nil {
		t.Fatalf("sub_value enum Kind shadowed by Outer.Kind must be rejected:\n%s", out)
	}
}
