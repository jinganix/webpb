package main

import (
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

func TestGenerateEmitsHelpersPerGoPackage(t *testing.T) {
	mkFile := func(name, pkg string) *descriptorpb.FileDescriptorProto {
		fileOpts := &descriptorpb.FileOptions{}
		proto.SetExtension(fileOpts, webpb.E_FOpts, &webpb.FileOpts{Go: &webpb.GoFileOpts{Package: proto.String(pkg)}})
		return &descriptorpb.FileDescriptorProto{
			Name:    proto.String(name),
			Package: proto.String("p" + pkg),
			Syntax:  proto.String("proto2"),
			Options: fileOpts,
			MessageType: []*descriptorpb.DescriptorProto{{
				Name: proto.String("M"),
				Field: []*descriptorpb.FieldDescriptorProto{{
					Name:         proto.String("v"),
					Number:       proto.Int32(1),
					Label:        descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
					Type:         descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
					DefaultValue: proto.String("x"),
				}},
			}},
		}
	}
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"a.proto", "b.proto"},
		ProtoFile:      []*descriptorpb.FileDescriptorProto{mkFile("a.proto", "pkga"), mkFile("b.proto", "pkgb")},
	}
	files, err := generate(req)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	names := map[string]bool{}
	for _, f := range files {
		names[f.GetName()] = true
	}
	// Both files use webpbPtr for their proto2 defaults, so each Go
	// package needs its own helpers file.
	if !names["pkga/webpb_helpers.pb.go"] || !names["pkgb/webpb_helpers.pb.go"] {
		t.Fatalf("expected one helpers file per Go package, got %v", names)
	}
}
