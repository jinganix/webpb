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

// In js_dts mode the package file only re-exported the enum types
// (export type { E } from "./E"), which does not bind the name
// locally: a message field typed with the enum failed tsc with
// TS2304. The shim now also imports the types so same-file messages
// can use them, and a string-valued enum default is emitted as the
// wire string asserted to the enum type (the .js split file carries
// no enum object whose member the default could read).
func TestTsJsDtsShimImportsTypesLocallyAndStringEnumDefault(t *testing.T) {
	kindOpts := &descriptorpb.EnumOptions{}
	proto.SetExtension(kindOpts, webpb.E_EOpts, &webpb.EnumOpts{
		Opt: &webpb.OptEnumOpts{StringValue: proto.Bool(true)},
	})
	kind := &descriptorpb.EnumDescriptorProto{
		Name:    proto.String("Kind"),
		Options: kindOpts,
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("KIND_A"), Number: proto.Int32(0)},
			{Name: proto.String("KIND_B"), Number: proto.Int32(1)},
		},
	}
	enumField := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("kind"), Number: proto.Int32(1),
		Label:        descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:         descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(),
		TypeName:     proto.String(".p.Kind"),
		DefaultValue: proto.String("KIND_B"),
	}
	msg := &descriptorpb.DescriptorProto{
		Name:  proto.String("M"),
		Field: []*descriptorpb.FieldDescriptorProto{enumField},
	}
	fileOpts := &descriptorpb.FileOptions{}
	proto.SetExtension(fileOpts, webpb.E_FOpts, &webpb.FileOpts{
		Ts: &webpb.TsFileOpts{EnumEmitMode: proto.String("js_dts")},
	})
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"),
		Options:     fileOpts,
		MessageType: []*descriptorpb.DescriptorProto{msg},
		EnumType:    []*descriptorpb.EnumDescriptorProto{kind},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	files := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(files, files), fd)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !strings.Contains(out.MainTS, `import type {`) || !strings.Contains(out.MainTS, `Kind,`) {
		t.Fatalf("js_dts shim must import the enum type locally for same-file fields:\n%s", out.MainTS)
	}
	if !strings.Contains(out.MainTS, `= "KIND_B" as Kind;`) {
		t.Fatalf("string enum default in js_dts mode must be the wire string asserted to the type:\n%s", out.MainTS)
	}
	if strings.Contains(out.MainTS, "Kind.KIND_B") {
		t.Fatalf("js_dts mode has no enum object to read a member from:\n%s", out.MainTS)
	}
	// The split files are still emitted.
	foundJS, foundDTS := false, false
	for name := range out.Extra {
		if strings.HasSuffix(name, "Kind.js") {
			foundJS = true
		}
		if strings.HasSuffix(name, "Kind.d.ts") {
			foundDTS = true
		}
	}
	if !foundJS || !foundDTS {
		t.Fatalf("expected Kind.js and Kind.d.ts split files, got %v", out.Extra)
	}
}
