package gogen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/gogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func goEnumField(name string, num int32, typeName, def string) *descriptorpb.FieldDescriptorProto {
	f := msgField(name, num, typeName)
	f.Type = descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum()
	if def != "" {
		f.DefaultValue = proto.String(def)
	}
	return f
}

func outer() *descriptorpb.DescriptorProto {
	return &descriptorpb.DescriptorProto{
		Name: proto.String("Outer"),
		NestedType: []*descriptorpb.DescriptorProto{{
			Name:  proto.String("Inner"),
			Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
		}},
		EnumType: []*descriptorpb.EnumDescriptorProto{enum("Kind", "K1", "K2")},
	}
}

func TestGoCrossFileNestedTypeNamesFlattened(t *testing.T) {
	// Cross-file references are placeholders with broken Parent chains;
	// the reference must use the flattened defined name
	// (po.Outer_Kind / *po.Outer_Inner), not the simple name.
	fdO := goBuildFile(t, goFileProto("o.proto", "po", "example.com/po;po", outer()))
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{
		msgField("inner", 1, ".po.Outer.Inner"), goEnumField("kind", 2, ".po.Outer.Kind", ""),
	}}
	pm := goFileProto("m.proto", "pc", "example.com/pc;pc", m)
	pm.Dependency = []string{"o.proto"}
	fdM := goBuildFile(t, pm, fdO)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fdO, fdM}, fdM, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, "*po.Outer_Inner") || !strings.Contains(out.Content, "po.Outer_Kind") {
		t.Fatalf("cross-file nested references must be flattened:\n%s", out.Content)
	}
	if strings.Contains(out.Content, "po.Kind") && !strings.Contains(out.Content, "po.Outer_Kind") {
		t.Fatalf("simple-name nested reference po.Kind does not compile:\n%s", out.Content)
	}
}

func TestGoCrossFileEnumDefaultsKept(t *testing.T) {
	pe := goFileProto("e.proto", "pe", "example.com/pe;pe")
	pe.Syntax = proto.String("proto2")
	pe.EnumType = []*descriptorpb.EnumDescriptorProto{enum("Color", "RED", "GREEN")}
	fdE2 := goBuildFile(t, pe)
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{
		goEnumField("c", 1, ".pe.Color", "GREEN"),
	}}
	pm := goFileProto("m.proto", "pm", "example.com/pm;pm", m)
	pm.Syntax = proto.String("proto2")
	pm.Dependency = []string{"e.proto"}
	fdM := goBuildFile(t, pm, fdE2)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fdE2, fdM}, fdM, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, "Color_GREEN") {
		t.Fatalf("cross-file enum default GREEN dropped:\n%s", out.Content)
	}
}

func TestGoLowercaseTypeNamesExported(t *testing.T) {
	// Lowercase proto type names must emit exported Go types; otherwise
	// cross-package references (pa.foo) cannot compile at all.
	foo := &descriptorpb.DescriptorProto{Name: proto.String("foo"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
	pa := goFileProto("a.proto", "pa", "example.com/pa;pa", foo)
	pa.EnumType = []*descriptorpb.EnumDescriptorProto{enum("kind", "A", "B")}
	fdA := goBuildFile(t, pa)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fdA}, fdA, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, "type Foo struct") || !strings.Contains(out.Content, "type Kind int32") {
		t.Fatalf("lowercase types must be exported:\n%s", out.Content)
	}
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{
		msgField("f", 1, ".pa.foo"), goEnumField("k", 2, ".pa.kind", ""),
	}}
	pb := goFileProto("b.proto", "pb", "example.com/pb;pb", m)
	pb.Dependency = []string{"a.proto"}
	fdB := goBuildFile(t, pb, fdA)
	outB, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fdA, fdB}, fdB, gogen.Options{})
	if err != nil {
		t.Fatalf("gen B: %v", err)
	}
	if !strings.Contains(outB.Content, "*pa.Foo") || !strings.Contains(outB.Content, "pa.Kind") {
		t.Fatalf("cross-package lowercase references must be exported:\n%s", outB.Content)
	}
}

func TestGoLowercaseCollidesWithUppercaseRejected(t *testing.T) {
	// Exporting foo->Foo makes foo and Foo the same Go type name in one
	// package; generation must reject instead of emitting duplicates.
	lower := &descriptorpb.DescriptorProto{Name: proto.String("foo"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
	upper := &descriptorpb.DescriptorProto{Name: proto.String("Foo"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
	fd := goFile(lower, upper)
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
		t.Fatal("messages foo and Foo collide as Go type Foo and must be rejected")
	}
}

func TestGoEmbeddedQueryPlaceholderRejected(t *testing.T) {
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsP(&webpb.OptMessageOpts{Path: proto.String("/x?q=pre{v}post")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	fd := goFile(m)
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
		t.Fatal("embedded query placeholder must be rejected at generation")
	}
}
