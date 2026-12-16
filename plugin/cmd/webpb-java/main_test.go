package main

import (
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestGenerateRejectsDuplicateJavaOutputFile(t *testing.T) {
	mkFile := func(name, pkg string) *descriptorpb.FileDescriptorProto {
		return &descriptorpb.FileDescriptorProto{
			Name:    proto.String(name),
			Package: proto.String(pkg),
			Syntax:  proto.String("proto2"),
			Options: &descriptorpb.FileOptions{JavaPackage: proto.String("com.example.same")},
			MessageType: []*descriptorpb.DescriptorProto{{
				Name: proto.String("Foo"),
				Field: []*descriptorpb.FieldDescriptorProto{{
					Name:   proto.String("v"),
					Number: proto.Int32(1),
					Label:  descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
					Type:   descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
				}},
			}},
		}
	}
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"a.proto", "b.proto"},
		ProtoFile: []*descriptorpb.FileDescriptorProto{
			mkFile("a.proto", "pa"),
			mkFile("b.proto", "pb"),
		},
	}
	if _, err := generate(req); err == nil {
		t.Fatal("two proto files emitting the same Java file with different content must be rejected")
	}
}

func TestGenerateRejectsPluginParameter(t *testing.T) {
	// webpb-protoc-java takes no plugin parameters; silently dropping
	// --webpb_opt=paths=source_relative would write files to
	// unexpected locations with no signal.
	for _, param := range []string{"paths=source_relative", "foo=bar", "  x=1  "} {
		req := &pluginpb.CodeGeneratorRequest{Parameter: &param}
		if _, err := generate(req); err == nil {
			t.Fatalf("parameter %q must be rejected", param)
		}
	}
	// An empty parameter (no --webpb_opt flag) stays valid.
	req := &pluginpb.CodeGeneratorRequest{}
	if _, err := generate(req); err != nil {
		t.Fatalf("empty parameter must be accepted, got %v", err)
	}
}
