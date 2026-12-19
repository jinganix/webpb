package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestTsCrossFileNestedAugmentTarget(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"), Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}
	user := &descriptorpb.DescriptorProto{
		Name:       proto.String("User"),
		Options:    msgOptsFor(&webpb.OptMessageOpts{Open: proto.Bool(true), FieldReserve: proto.Int32(10)}),
		Field:      []*descriptorpb.FieldDescriptorProto{strField("id", 1, "")},
		NestedType: []*descriptorpb.DescriptorProto{inner},
	}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{user}}
	fdO := tsFileP2(t, "o.proto", "po", []*descriptorpb.DescriptorProto{outer}, nil)
	aug := &descriptorpb.DescriptorProto{
		Name:    proto.String("Aug"),
		Options: msgOptsFor(&webpb.OptMessageOpts{AugmentOf: proto.String("po.Outer.User")}),
		Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("inn", 1001, ".po.Outer.User.Inner")},
	}
	fdA := tsFileP2(t, "aug.proto", "pc", []*descriptorpb.DescriptorProto{aug}, nil, fdO)
	out, err := tsGenerate(t, fdO, []protoreflect.FileDescriptor{fdO, fdA})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, "Outer.User.IInner") && !strings.Contains(out, "Outer.IInner") {
		t.Fatalf("augment field typed by nested Inner must reference the nested interface:\n%s", out)
	}
	if !strings.Contains(out, ".create(p.inn)") {
		t.Fatalf("augment field must convert via nested create:\n%s", out)
	}
}

func TestTsCrossFileNestedBaseSubtype(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsFor(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("type", 1, "")},
	}
	outerB := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{base}}
	fdB := tsFileP2(t, "b.proto", "po", []*descriptorpb.DescriptorProto{outerB}, nil)
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("po.Outer.Base"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	fdS := tsFileP2(t, "s.proto", "pc", []*descriptorpb.DescriptorProto{sub}, nil, fdB)
	all := []protoreflect.FileDescriptor{fdB, fdS}
	out, err := tsGenerate(t, fdS, all)
	if err != nil {
		t.Fatalf("gen sub: %v", err)
	}
	if !strings.Contains(out, `extends po.Outer.Base<"x">`) {
		t.Fatalf("subtype of nested cross-file base must extend po.Outer.Base:\n%s", out)
	}
	files, err := (&tsgen.SubTypesGenerator{}).Generate(all, all)
	if err != nil {
		t.Fatalf("subtypes gen: %v", err)
	}
	content := files["BaseTypes.ts"]
	if !strings.Contains(content, "pc.ISub") {
		t.Fatalf("BaseTypes must union the cross-file subtype:\n%s", content)
	}
}

func TestTsDeepNestedEnumCrossFile(t *testing.T) {
	// Enum nested two levels deep (Outer.Inner.Kind) referenced from
	// another file must reference the namespace chain.
	kind := tsEnum("Kind", "A", "B")
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"), EnumType: []*descriptorpb.EnumDescriptorProto{kind}}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{inner}}
	fdO := tsFileP2(t, "o.proto", "po", []*descriptorpb.DescriptorProto{outer}, nil)
	f := strField("k", 1, ".po.Outer.Inner.Kind")
	f.Type = descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum()
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fdM := tsFileP2(t, "m.proto", "pc", []*descriptorpb.DescriptorProto{m}, nil, fdO)
	out, err := tsGenerate(t, fdM, []protoreflect.FileDescriptor{fdO, fdM})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, "Outer.Inner.Kind") {
		t.Fatalf("deep nested enum reference must be Outer.Inner.Kind:\n%s", out)
	}
}

func TestTsNegativeEnumDefault(t *testing.T) {
	enum := &descriptorpb.EnumDescriptorProto{
		Name: proto.String("Sign"),
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("NEG"), Number: proto.Int32(-1)},
			{Name: proto.String("ZERO"), Number: proto.Int32(0)},
		},
	}
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{
		enumField("s", 1, ".p.Sign", "NEG"),
	}}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{m}, []*descriptorpb.EnumDescriptorProto{enum})
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, "s: Sign | null = -1;") {
		t.Fatalf("negative enum default must render -1:\n%s", out)
	}
}

func TestTsMapFinalPlaceholderAccepted(t *testing.T) {
	entry := &descriptorpb.DescriptorProto{Name: proto.String("AttrsEntry"), Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
		Field: []*descriptorpb.FieldDescriptorProto{strField("key", 1, ""), strField("value", 2, "")}}
	attrs := tsStrField("attrs", 1, ".p.M.AttrsEntry")
	attrs.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	build := func(path string) protoreflect.FileDescriptor {
		m := &descriptorpb.DescriptorProto{
			Name:       proto.String("M"),
			Options:    msgOptsFor(&webpb.OptMessageOpts{Path: proto.String(path)}),
			Field:      []*descriptorpb.FieldDescriptorProto{attrs},
			NestedType: []*descriptorpb.DescriptorProto{entry},
		}
		return tsFile([]*descriptorpb.DescriptorProto{m}, nil)
	}
	fd := build("/x?attrs={attrs}")
	if _, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd}); err != nil {
		t.Fatalf("query map final placeholder must stay valid: %v", err)
	}
	pathFd := build("/x/{attrs}")
	if _, err := tsGenerate(t, pathFd, []protoreflect.FileDescriptor{pathFd}); err == nil {
		t.Fatal("path map final placeholder must be rejected")
	}
}

func TestTsMessageAndBytesFinalPlaceholderRejected(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"), Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}
	cases := map[string]*descriptorpb.FieldDescriptorProto{
		"message": tsStrField("f", 1, ".p.Inner"),
		"bytes": func() *descriptorpb.FieldDescriptorProto {
			f := strField("f", 1, "")
			f.Type = descriptorpb.FieldDescriptorProto_TYPE_BYTES.Enum()
			return f
		}(),
	}
	for name, f := range cases {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: msgOptsFor(&webpb.OptMessageOpts{Path: proto.String("/x/{f}")}),
			Field:   []*descriptorpb.FieldDescriptorProto{f},
		}
		fd := tsFile([]*descriptorpb.DescriptorProto{inner, m}, nil)
		if _, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd}); err == nil {
			t.Fatalf("%s final placeholder must be rejected (no agreed rendering across runtimes)", name)
		}
	}
}

func TestTsLowercaseMethodUppercased(t *testing.T) {
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Method: proto.String("get")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{m}, nil)
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, `static METHOD = "GET";`) || !strings.Contains(out, `method: "GET"`) {
		t.Fatalf("lowercase method must be emitted uppercase like Java RequestMethod constants:\n%s", out)
	}
}

func TestTsGlobalTypeNamesRejected(t *testing.T) {
	// Generated code references the global Record<K, V> utility type
	// for map fields and Uint8Array for bytes; classes with those
	// names shadow the globals in their own module.
	for _, name := range []string{"Record", "Uint8Array"} {
		m := &descriptorpb.DescriptorProto{Name: proto.String(name), Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}
		fd := tsFile([]*descriptorpb.DescriptorProto{m}, nil)
		if _, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd}); err == nil {
			t.Fatalf("TS type %s must be rejected (shadows a global the generated code references)", name)
		}
	}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), EnumType: []*descriptorpb.EnumDescriptorProto{tsEnum("Record", "A")}}
	fd := tsFile([]*descriptorpb.DescriptorProto{outer}, nil)
	if _, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd}); err == nil {
		t.Fatal("nested TS enum Record must be rejected")
	}
}

func TestTsExtendsWellKnownRejected(t *testing.T) {
	wm := &descriptorpb.DescriptorProto{Name: proto.String("Timestamp"), Field: []*descriptorpb.FieldDescriptorProto{strField("seconds", 1, "")}}
	fdW := tsFileP2(t, "google/protobuf/timestamp.proto", "google.protobuf", []*descriptorpb.DescriptorProto{wm}, nil)
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("google.protobuf.Timestamp")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	fdM := tsFileP2(t, "m.proto", "pm", []*descriptorpb.DescriptorProto{m}, nil, fdW)
	if _, err := tsGenerate(t, fdM, []protoreflect.FileDescriptor{fdW, fdM}); err == nil {
		t.Fatal("extends of a well-known type must be rejected (no generated TS base class exists)")
	}
}
