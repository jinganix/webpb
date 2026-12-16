package gogen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/gogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// A subtype registration block uses the webpb runtime but not fmt; a
// file whose messages carry no path placeholders must not import fmt
// (unused imports are a Go compile error).
func TestGoSubtypeFileWithoutPathOmitsFmtImport(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsP(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field:   []*descriptorpb.FieldDescriptorProto{fieldP("type", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING)},
	}
	fdA, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("pa"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{base},
	}, nil)
	if err != nil {
		t.Fatalf("build A: %v", err)
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{fieldP("v", 1, descriptorpb.FieldDescriptorProto_TYPE_INT32)},
	}
	fdB, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("b.proto"), Package: proto.String("pb"), Syntax: proto.String("proto3"),
		Dependency:  []string{"a.proto"},
		MessageType: []*descriptorpb.DescriptorProto{sub},
	}, probeResolver{map[string]protoreflect.FileDescriptor{"a.proto": fdA}})
	if err != nil {
		t.Fatalf("build B: %v", err)
	}
	all := []protoreflect.FileDescriptor{fdA, fdB}
	outB, err := gogen.NewGenerator().Generate(all, fdB, gogen.Options{})
	if err != nil {
		t.Fatalf("gen B: %v", err)
	}
	if strings.Contains(outB.Content, "\"fmt\"") {
		t.Fatalf("subtype file without path placeholders must not import fmt:\n%s", outB.Content)
	}
	if !strings.Contains(outB.Content, "webpb.Populate") {
		t.Fatalf("subtype registration must keep the webpb runtime import:\n%s", outB.Content)
	}
}
