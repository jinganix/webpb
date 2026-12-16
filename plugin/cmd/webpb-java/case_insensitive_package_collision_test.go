package main

import (
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// Two java_package values differing only by case write into one directory
// on macOS/Windows, leaving two conflicting package declarations there.
// The plugin must reject the request before protoc writes any file.
func TestGenerateRejectsCaseOnlyJavaPackages(t *testing.T) {
	file := func(name, pkg, javaPkg string) *descriptorpb.FileDescriptorProto {
		return &descriptorpb.FileDescriptorProto{
			Name:    proto.String(name),
			Package: proto.String(pkg),
			Syntax:  proto.String("proto3"),
			Options: &descriptorpb.FileOptions{JavaPackage: proto.String(javaPkg)},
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
			file("a.proto", "pa", "same.Pkg"),
			file("b.proto", "pb", "same.pkg"),
		},
	}
	if _, err := generate(req); err == nil {
		t.Fatal("expected case-only java_package collision to be rejected")
	}
}
