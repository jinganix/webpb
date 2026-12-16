package tsgen_test

import (
	"testing"

	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Message M generates interface IM; a second message named IM would
// declare class IM in the same module. Generation must reject instead.
func TestTsInterfacePrefixCollisionRejected(t *testing.T) {
	var msgs []*descriptorpb.DescriptorProto
	for _, n := range []string{"M", "IM"} {
		msgs = append(msgs, &descriptorpb.DescriptorProto{
			Name:  proto.String(n),
			Field: []*descriptorpb.FieldDescriptorProto{tsStrField("v", 1, "")},
		})
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: msgs,
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	if _, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd); err == nil {
		t.Fatal("message IM colliding with generated interface IM of M must be rejected")
	}
}

// Enum Kind also generates const enum ConstKind; an enum literally named
// ConstKind collides with that derived name and must be rejected.
func TestTsConstEnumPrefixCollisionRejected(t *testing.T) {
	fd := tsFileP2(t, "a.proto", "p", nil, []*descriptorpb.EnumDescriptorProto{
		tsEnum("Kind", "A"), tsEnum("ConstKind", "B"),
	})
	all := []protoreflect.FileDescriptor{fd}
	if _, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd); err == nil {
		t.Fatal("enum ConstKind colliding with derived const enum of Kind must be rejected")
	}
}
