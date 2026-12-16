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

// Round 2 regression probes for the round-1 EffectivePackage and
// SegmentGroup query-slash fixes.

func TestTsNestedEnumInvalidEmitModeRejected(t *testing.T) {
	enum := tsEnum("Kind", "A")
	o := &descriptorpb.EnumOptions{}
	proto.SetExtension(o, webpb.E_EOpts, &webpb.EnumOpts{Ts: &webpb.TsEnumOpts{EnumEmitMode: proto.String("bogus")}})
	enum.Options = o
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), EnumType: []*descriptorpb.EnumDescriptorProto{enum}}
	fd := tsFile([]*descriptorpb.DescriptorProto{outer}, nil)
	if _, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd}); err == nil {
		t.Fatal("nested enum with invalid enum_emit_mode must be rejected")
	}
}

func TestTsJsDtsEnumNamedSameAsDerivedPackage(t *testing.T) {
	enum := tsEnum("dep", "A", "B")
	o := &descriptorpb.EnumOptions{}
	proto.SetExtension(o, webpb.E_EOpts, &webpb.EnumOpts{Ts: &webpb.TsEnumOpts{EnumEmitMode: proto.String("js_dts")}})
	enum.Options = o
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("dep.proto"), Syntax: proto.String("proto3"),
		EnumType: []*descriptorpb.EnumDescriptorProto{enum},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext([]protoreflect.FileDescriptor{fd}, []protoreflect.FileDescriptor{fd}), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Contains(out.MainTS, `from "./dep"`) {
		t.Fatalf("js_dts enum named like derived package must fall back to inline, not self-shim:\n%s extra=%v", out.MainTS, out.Extra)
	}
	if !strings.Contains(out.MainTS, "enum dep") {
		t.Fatalf("expected inline enum dep in main output:\n%s extra=%v", out.MainTS, out.Extra)
	}
}

func TestTsQueryOnlyLeadingSlashPathGenerates(t *testing.T) {
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Path: proto.String("/a={v}&b=text/plain")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{m}, nil)
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, "\"a\": this.v") && !strings.Contains(out, `"a":`) {
		t.Fatalf("query-only accessor must be emitted as query entry:\\n%s", out)
	}
	if !strings.Contains(out, `"b": "text/plain"`) {
		t.Fatalf("literal query slash value must be one entry:\\n%s", out)
	}
}

func TestTsEmbeddedPlaceholderWithSlashRejected(t *testing.T) {
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Path: proto.String("/x?a={v}/b")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{m}, nil)
	if _, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd}); err == nil {
		t.Fatal("query placeholder followed by /literal must be rejected, not silently split")
	}
}
