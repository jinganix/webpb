package main

import (
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// Two Go packages that differ only by case land in one directory on a
// case-insensitive filesystem, with conflicting `package` clauses. The
// plugin must reject the request instead of emitting both files.
func TestGenerateRejectsCaseOnlyGoPackageNames(t *testing.T) {
	file := func(name, pkg, goPkg string) *descriptorpb.FileDescriptorProto {
		return &descriptorpb.FileDescriptorProto{
			Name:    proto.String(name),
			Package: proto.String(pkg),
			Syntax:  proto.String("proto3"),
			Options: &descriptorpb.FileOptions{GoPackage: proto.String(goPkg)},
			MessageType: []*descriptorpb.DescriptorProto{{
				Name: proto.String("M" + pkg),
				Field: []*descriptorpb.FieldDescriptorProto{{
					Name:   proto.String("v"),
					Number: proto.Int32(1),
					Label:  descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
					Type:   descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(),
				}},
			}},
		}
	}
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"a.proto", "b.proto"},
		ProtoFile: []*descriptorpb.FileDescriptorProto{
			file("a.proto", "pa", "example.com/x;Foo"),
			file("b.proto", "pb", "example.com/x;foo"),
		},
	}
	if _, err := generate(req); err == nil {
		t.Fatal("expected case-only Go package collision to be rejected")
	}
}
