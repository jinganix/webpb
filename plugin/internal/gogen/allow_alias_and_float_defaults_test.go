package gogen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/gogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestGoAllowAliasEnumGenerates(t *testing.T) {
	e := enum("Kind", "K_UNSPEC", "K_A", "K_B")
	e.Value[2].Number = proto.Int32(1)
	e.Options = &descriptorpb.EnumOptions{AllowAlias: proto.Bool(true)}
	kind := msgField("kind", 1, ".p.Kind")
	kind.Type = descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum()
	kind.DefaultValue = proto.String("K_B")
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{kind}}
	p := goFileProto("a.proto", "p", "example.com/p;p", m)
	p.EnumType = []*descriptorpb.EnumDescriptorProto{e}
	p.Syntax = proto.String("proto2")
	fd := goBuildFile(t, p)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("allow_alias enum must generate: %v", err)
	}
	if !strings.Contains(out.Content, "Kind_K_B") {
		t.Fatalf("allow_alias value K_B missing:\n%s", out.Content)
	}
}

// float64(-0) is +0 in Go (untyped constants carry no sign), so a -0.0
// default must go through math.Copysign to keep the sign.
func TestGoNegativeZeroFloatDefaultKeepsSign(t *testing.T) {
	for _, typ := range []descriptorpb.FieldDescriptorProto_Type{
		descriptorpb.FieldDescriptorProto_TYPE_FLOAT,
		descriptorpb.FieldDescriptorProto_TYPE_DOUBLE,
	} {
		f := msgField("x", 1, "")
		f.Type = typ.Enum()
		f.DefaultValue = proto.String("-0.0")
		m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
		p := goFileProto("a.proto", "p", "example.com/p;p", m)
		p.Syntax = proto.String("proto2")
		fd := goBuildFile(t, p)
		out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
		if err != nil {
			t.Fatalf("gen %v: %v", typ, err)
		}
		if !strings.Contains(out.Content, "math.Copysign(0, -1)") {
			t.Fatalf("-0.0 default for %v must keep its sign via math.Copysign:\n%s", typ, out.Content)
		}
		if !strings.Contains(out.Content, "\"math\"") {
			t.Fatalf("math import missing for Copysign default:\n%s", out.Content)
		}
	}
}
