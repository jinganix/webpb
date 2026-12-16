package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func tsExtendsMsg(name, extends string, fields ...*descriptorpb.FieldDescriptorProto) *descriptorpb.DescriptorProto {
	m := &descriptorpb.DescriptorProto{Name: proto.String(name), Field: fields}
	if extends != "" {
		opts := &descriptorpb.MessageOptions{}
		proto.SetExtension(opts, webpb.E_MOpts, &webpb.MessageOpts{
			Opt: &webpb.OptMessageOpts{Extends: proto.String(extends)},
		})
		m.Options = opts
	}
	return m
}

func tsOrderFile(t *testing.T, msgs ...*descriptorpb.DescriptorProto) protoreflect.FileDescriptor {
	t.Helper()
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name:        proto.String("a.proto"),
		Package:     proto.String("p"),
		Syntax:      proto.String("proto3"),
		MessageType: msgs,
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return fd
}

func tsGenerateMain(t *testing.T, fd protoreflect.FileDescriptor) string {
	t.Helper()
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if out.MainTS == "" {
		t.Fatal("empty MainTS")
	}
	return out.MainTS
}

// A class `extends` clause is evaluated when the class is defined, so a
// same-file parent declared after its child (legal proto, common order)
// must be emitted first: tsc rejects the forward form (TS2449) and the
// emitted JS throws a TDZ ReferenceError at module load.
func TestTsForwardExtendsEmittedAfterParent(t *testing.T) {
	child := tsExtendsMsg("Child", "Parent", tsStrField("c", 1, ""))
	parent := tsExtendsMsg("Parent", "", tsStrField("p", 1, ""))
	fd := tsOrderFile(t, child, parent)
	main := tsGenerateMain(t, fd)
	parentIdx := strings.Index(main, "export class Parent ")
	childIdx := strings.Index(main, "export class Child ")
	if parentIdx < 0 || childIdx < 0 {
		t.Fatalf("missing class declarations:\n%s", main)
	}
	if parentIdx > childIdx {
		t.Fatalf("Parent must be emitted before Child (forward extends):\n%s", main)
	}
}

// The same forward reference inside a namespace: nested Child extends a
// later sibling nested Parent.
func TestTsNestedForwardExtendsOrder(t *testing.T) {
	nestedChild := tsExtendsMsg("Child", "Outer.Parent", tsStrField("c", 1, ""))
	nestedParent := tsExtendsMsg("Parent", "", tsStrField("p", 1, ""))
	outer := &descriptorpb.DescriptorProto{
		Name:       proto.String("Outer"),
		NestedType: []*descriptorpb.DescriptorProto{nestedChild, nestedParent},
	}
	fd := tsOrderFile(t, outer)
	main := tsGenerateMain(t, fd)
	parentIdx := strings.Index(main, "class Parent ")
	childIdx := strings.Index(main, "class Child ")
	if parentIdx < 0 || childIdx < 0 {
		t.Fatalf("missing nested class declarations:\n%s", main)
	}
	if parentIdx > childIdx {
		t.Fatalf("nested Parent must be emitted before nested Child:\n%s", main)
	}
}

// A top-level message whose *nested* child extends a later top-level
// message: the child's extends clause sits inside the outer block, so the
// outer block must move after the target as well.
func TestTsNestedChildForwardExtendsOrdersOuterBlock(t *testing.T) {
	inner := tsExtendsMsg("Inner", "Later", tsStrField("c", 1, ""))
	outer := &descriptorpb.DescriptorProto{
		Name:       proto.String("Outer"),
		NestedType: []*descriptorpb.DescriptorProto{inner},
	}
	later := tsExtendsMsg("Later", "", tsStrField("p", 1, ""))
	fd := tsOrderFile(t, outer, later)
	main := tsGenerateMain(t, fd)
	laterIdx := strings.Index(main, "export class Later ")
	outerIdx := strings.Index(main, "export class Outer ")
	if laterIdx < 0 || outerIdx < 0 {
		t.Fatalf("missing class declarations:\n%s", main)
	}
	if laterIdx > outerIdx {
		t.Fatalf("Later must be emitted before Outer (nested forward extends):\n%s", main)
	}
}
