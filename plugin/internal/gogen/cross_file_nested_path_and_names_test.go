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

func TestGoCrossFileNestedAugmentTarget(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
	user := &descriptorpb.DescriptorProto{
		Name:    proto.String("User"),
		Options: msgOptsP(&webpb.OptMessageOpts{Open: proto.Bool(true), FieldReserve: proto.Int32(10)}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("id", 1, "")},
	}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{user, inner}}
	fdO := goBuildFile(t, goFileProto("o.proto", "po", "example.com/po;po", outer))
	aug := &descriptorpb.DescriptorProto{
		Name:    proto.String("Aug"),
		Options: msgOptsP(&webpb.OptMessageOpts{AugmentOf: proto.String("po.Outer.User")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("inn", 1001, ".po.Outer.Inner")},
	}
	pa := goFileProto("aug.proto", "pc", "example.com/pc;pc", aug)
	pa.Dependency = []string{"o.proto"}
	fdA := goBuildFile(t, pa, fdO)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fdO, fdA}, fdO, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, "Inn *Outer_Inner") {
		t.Fatalf("augment field typed by nested Inner must merge flattened:\n%s", out.Content)
	}
}

func TestGoCrossFileNestedBaseSubtype(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsP(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("type", 1, "")},
	}
	outerB := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{base}}
	fdB := goBuildFile(t, goFileProto("b.proto", "po", "example.com/po;po", outerB))
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("po.Outer.Base"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	ps := goFileProto("s.proto", "pc", "example.com/pc;pc", sub)
	ps.Dependency = []string{"b.proto"}
	fdS := goBuildFile(t, ps, fdB)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fdB, fdS}, fdS, gogen.Options{})
	if err != nil {
		t.Fatalf("gen sub: %v", err)
	}
	if !strings.Contains(out.Content, "po.Outer_BaseSubTypes.Register") {
		t.Fatalf("subtype registration must target the nested base registry:\n%s", out.Content)
	}
}

func TestGoDeepNestedCrossFileFlattened(t *testing.T) {
	deep := &descriptorpb.DescriptorProto{Name: proto.String("Deep"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
	kind := enum("Kind", "A")
	inner := &descriptorpb.DescriptorProto{
		Name:       proto.String("Inner"),
		NestedType: []*descriptorpb.DescriptorProto{deep},
		EnumType:   []*descriptorpb.EnumDescriptorProto{kind},
	}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{inner}}
	fdO := goBuildFile(t, goFileProto("o.proto", "po", "example.com/po;po", outer))
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{
		msgField("d", 1, ".po.Outer.Inner.Deep"), goEnumField("k", 2, ".po.Outer.Inner.Kind", ""),
	}}
	pm := goFileProto("m.proto", "pc", "example.com/pc;pc", m)
	pm.Dependency = []string{"o.proto"}
	fdM := goBuildFile(t, pm, fdO)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fdO, fdM}, fdM, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, "*po.Outer_Inner_Deep") || !strings.Contains(out.Content, "po.Outer_Inner_Kind") {
		t.Fatalf("deep nested cross-file references must flatten fully:\n%s", out.Content)
	}
}

func TestGoMapFinalPlaceholderAccepted(t *testing.T) {
	entry := &descriptorpb.DescriptorProto{Name: proto.String("AttrsEntry"), Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
		Field: []*descriptorpb.FieldDescriptorProto{msgField("key", 1, ""), msgField("value", 2, "")}}
	attrs := msgField("attrs", 1, ".p.M.AttrsEntry")
	attrs.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	build := func(path string) protoreflect.FileDescriptor {
		m := &descriptorpb.DescriptorProto{
			Name:       proto.String("M"),
			Options:    msgOptsP(&webpb.OptMessageOpts{Path: proto.String(path)}),
			Field:      []*descriptorpb.FieldDescriptorProto{attrs},
			NestedType: []*descriptorpb.DescriptorProto{entry},
		}
		return goFile(m)
	}
	fd := build("/x?attrs={attrs}")
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err != nil {
		t.Fatalf("query map final placeholder must stay valid: %v", err)
	}
	pathFd := build("/x/{attrs}")
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{pathFd}, pathFd, gogen.Options{}); err == nil {
		t.Fatal("path map final placeholder must be rejected")
	}
}

func TestGoMessageAndBytesFinalPlaceholderRejected(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
	bytesF := msgField("f", 1, "")
	bytesF.Type = descriptorpb.FieldDescriptorProto_TYPE_BYTES.Enum()
	cases := map[string]*descriptorpb.FieldDescriptorProto{
		"message": msgField("f", 1, ".p.Inner"),
		"bytes":   bytesF,
	}
	for name, f := range cases {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: msgOptsP(&webpb.OptMessageOpts{Path: proto.String("/x/{f}")}),
			Field:   []*descriptorpb.FieldDescriptorProto{f},
		}
		fd := goFile(inner, m)
		if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
			t.Fatalf("%s final placeholder must be rejected (Go PathValue dumps struct/bytes)", name)
		}
	}
}

func TestGoLowercaseMethodUppercased(t *testing.T) {
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsP(&webpb.OptMessageOpts{Method: proto.String("get")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	fd := goFile(m)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, "MMethod") || !strings.Contains(out.Content, `"GET"`) {
		t.Fatalf("lowercase method must be emitted uppercase like the other generators:\n%s", out.Content)
	}
}

func TestGoExtendsWellKnownRejected(t *testing.T) {
	wm := &descriptorpb.DescriptorProto{Name: proto.String("Timestamp"), Field: []*descriptorpb.FieldDescriptorProto{msgField("seconds", 1, "")}}
	fdW := goBuildFile(t, goFileProto("google/protobuf/timestamp.proto", "google.protobuf", "google.golang.org/protobuf/types/known/timestamppb;timestamppb", wm))
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("google.protobuf.Timestamp"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	pm := goFileProto("m.proto", "pm", "example.com/pm;pm", m)
	pm.Dependency = []string{"google/protobuf/timestamp.proto"}
	fdM := goBuildFile(t, pm, fdW)
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fdW, fdM}, fdM, gogen.Options{}); err == nil {
		t.Fatal("subtype registration against a well-known base must be rejected (no webpb registry exists there)")
	}
}

func TestGoUnderscoreOnlyTypeNameRejected(t *testing.T) {
	// exportGoTypeName cannot export "__"/"_", so cross-package
	// references would not compile; reject at generation.
	for _, name := range []string{"__", "_"} {
		m := &descriptorpb.DescriptorProto{Name: proto.String(name), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
		fd := goFile(m)
		if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
			t.Fatalf("Go type name %q (all underscores) must be rejected", name)
		}
	}
	// Leading-underscore names export normally.
	m := &descriptorpb.DescriptorProto{Name: proto.String("_Foo"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
	fd := goFile(m)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen _Foo: %v", err)
	}
	if !strings.Contains(out.Content, "type Foo struct") {
		t.Fatalf("_Foo must export as Foo:\n%s", out.Content)
	}
}
