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

// A negative enum value cannot be an unquoted object-literal key
// (`-1: "NEG"` is a JS/TS syntax error); ByValue keys must quote it in
// both the inline and the js_dts emission shapes.
func TestTsNegativeEnumByValueKeyQuoted(t *testing.T) {
	buildEnum := func() *descriptorpb.EnumDescriptorProto {
		eopts := &descriptorpb.EnumOptions{}
		proto.SetExtension(eopts, webpb.E_EOpts, &webpb.EnumOpts{Ts: &webpb.TsEnumOpts{
			EnumByName: proto.Bool(true), EnumByValue: proto.Bool(true), EnumHelpers: proto.Bool(true),
		}})
		return &descriptorpb.EnumDescriptorProto{
			Name:    proto.String("E"),
			Options: eopts,
			Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: proto.String("A"), Number: proto.Int32(0)},
				{Name: proto.String("NEG"), Number: proto.Int32(-1)},
			},
		}
	}

	// Inline shape.
	fd := tsFileP2(t, "a.proto", "p", nil, []*descriptorpb.EnumDescriptorProto{buildEnum()})
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.MainTS, `"-1": "NEG"`) {
		t.Fatalf("negative ByValue key must be quoted:\n%s", out.MainTS)
	}
	if strings.Contains(out.MainTS, `-1: "NEG"`) && !strings.Contains(out.MainTS, `"-1": "NEG"`) {
		t.Fatalf("unquoted negative keygen:\n%s", out.MainTS)
	}
	if !strings.Contains(out.MainTS, "0: \"A\"") {
		t.Fatalf("positive ByValue key stays unquoted:\n%s", out.MainTS)
	}

	// js_dts shape: the .d.ts type literal and the .js runtime map.
	fileOpts := &descriptorpb.FileOptions{}
	proto.SetExtension(fileOpts, webpb.E_FOpts, &webpb.FileOpts{Ts: &webpb.TsFileOpts{
		EnumEmitMode: proto.String("js_dts"),
	}})
	fd2, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("b.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"),
		Options:  fileOpts,
		EnumType: []*descriptorpb.EnumDescriptorProto{buildEnum()},
	}, nil)
	if err != nil {
		t.Fatalf("build js_dts file: %v", err)
	}
	all2 := []protoreflect.FileDescriptor{fd2}
	out2, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all2, all2), fd2)
	if err != nil {
		t.Fatalf("gen js_dts: %v", err)
	}
	joined := out2.MainTS
	for name, content := range out2.Extra {
		joined += "\n// " + name + "\n" + content
	}
	if !strings.Contains(joined, `readonly "-1": "NEG";`) {
		t.Fatalf("js_dts .d.ts negative key must be quoted:\n%s", joined)
	}
	if !strings.Contains(joined, `"-1": "NEG"`) {
		t.Fatalf("js_dts .js negative key must be quoted:\n%s", joined)
	}
}
