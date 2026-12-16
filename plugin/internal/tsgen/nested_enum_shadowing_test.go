package tsgen_test

import (
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestTsNestedEnumShadowsTopLevelFieldType(t *testing.T) {
	topKind := &descriptorpb.EnumDescriptorProto{Name: proto.String("Kind"), Value: []*descriptorpb.EnumValueDescriptorProto{
		{Name: proto.String("TOP_A"), Number: proto.Int32(0)},
	}}
	nestedKind := &descriptorpb.EnumDescriptorProto{Name: proto.String("Kind"), Value: []*descriptorpb.EnumValueDescriptorProto{
		{Name: proto.String("NESTED_A"), Number: proto.Int32(0)},
	}}
	kindField := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("kind"), Number: proto.Int32(1),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:  descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(), TypeName: proto.String(".p.Kind"),
	}
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"), Field: []*descriptorpb.FieldDescriptorProto{kindField}}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{inner}, EnumType: []*descriptorpb.EnumDescriptorProto{nestedKind}}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{outer}, EnumType: []*descriptorpb.EnumDescriptorProto{topKind},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err == nil {
		t.Fatalf("reference to top-level Kind from inside Outer namespace must be rejected (shadowed by Outer.Kind):\n%s", out)
	}
}
