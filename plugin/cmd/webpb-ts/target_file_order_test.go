package main

import (
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func orderTestFile(t *testing.T, name string, msgs ...*descriptorpb.DescriptorProto) protoreflect.FileDescriptor {
	t.Helper()
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name:        proto.String(name),
		Package:     proto.String("p"),
		Syntax:      proto.String("proto3"),
		MessageType: msgs,
	}, nil)
	if err != nil {
		t.Fatalf("build %s: %v", name, err)
	}
	return fd
}

func orderTestMsg(name, extends string) *descriptorpb.DescriptorProto {
	m := &descriptorpb.DescriptorProto{
		Name: proto.String(name),
		Field: []*descriptorpb.FieldDescriptorProto{{
			Name:     proto.String("v"),
			Number:   proto.Int32(1),
			Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			JsonName: proto.String("v"),
		}},
	}
	if extends != "" {
		opts := &descriptorpb.MessageOptions{}
		proto.SetExtension(opts, webpb.E_MOpts, &webpb.MessageOpts{
			Opt: &webpb.OptMessageOpts{Extends: proto.String(extends)},
		})
		m.Options = opts
	}
	return m
}

// protoc passes target files in command order; when the child file
// comes first, the merged same-package {Package}.ts would declare
// `class Child extends Base` before Base. Parent files must sort first.
func TestOrderTargetFilesPutsExtendsParentFirst(t *testing.T) {
	parent := orderTestFile(t, "base.proto", orderTestMsg("Base", ""))
	child := orderTestFile(t, "child.proto", orderTestMsg("Child", "Base"))
	ordered := orderTargetFiles([]protoreflect.FileDescriptor{parent, child},
		[]protoreflect.FileDescriptor{child, parent})
	if len(ordered) != 2 || ordered[0].Path() != "base.proto" || ordered[1].Path() != "child.proto" {
		t.Fatalf("parent file must come first, got %v", []string{ordered[0].Path(), ordered[1].Path()})
	}
	// Already-ordered input keeps its order (stable).
	again := orderTargetFiles([]protoreflect.FileDescriptor{parent, child},
		[]protoreflect.FileDescriptor{parent, child})
	if again[0].Path() != "base.proto" || again[1].Path() != "child.proto" {
		t.Fatal("already-ordered targets must be preserved")
	}
}
