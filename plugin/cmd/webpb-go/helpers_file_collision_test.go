package main

import (
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestGenerateRejectsHelpersFileCollision(t *testing.T) {
	f := &descriptorpb.FileDescriptorProto{
		Name: proto.String("webpb_helpers.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"),
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: proto.String("M"),
			Field: []*descriptorpb.FieldDescriptorProto{{
				Name: proto.String("v"), Number: proto.Int32(1),
				Label:        descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:         descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
				DefaultValue: proto.String("x"),
			}},
		}},
	}
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"webpb_helpers.proto"},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{f},
	}
	files, err := generate(req)
	if err == nil {
		names := []string{}
		for _, file := range files {
			names = append(names, file.GetName())
		}
		t.Fatalf("helpers file collides with generated webpb_helpers.pb.go and must be rejected, got %v", names)
	}
}
