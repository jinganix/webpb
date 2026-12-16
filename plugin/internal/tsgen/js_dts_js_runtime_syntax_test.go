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

// The js_dts runtime files are loaded as plain JavaScript (bundlers
// import the .js directly without tsc inlining, per the README), so
// they must not contain TypeScript-only syntax such as `as const`:
// Node rejects `} as const;` with "Unexpected identifier 'as'". The
// readonly literal types belong to the sibling .d.ts only.
func TestJsDtsRuntimeFilesContainNoTypeScriptSyntax(t *testing.T) {
	fileOpts := &descriptorpb.FileOptions{}
	proto.SetExtension(fileOpts, webpb.E_FOpts, &webpb.FileOpts{Ts: &webpb.TsFileOpts{
		EnumEmitMode: proto.String("js_dts"),
	}})
	eopts := &descriptorpb.EnumOptions{}
	proto.SetExtension(eopts, webpb.E_EOpts, &webpb.EnumOpts{Ts: &webpb.TsEnumOpts{
		EnumByName: proto.Bool(true), EnumByValue: proto.Bool(true), EnumHelpers: proto.Bool(true),
	}})
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("b.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"),
		Options: fileOpts,
		EnumType: []*descriptorpb.EnumDescriptorProto{{
			Name:    proto.String("E"),
			Options: eopts,
			Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: proto.String("A"), Number: proto.Int32(0)},
				{Name: proto.String("B"), Number: proto.Int32(1)},
			},
		}},
	}, nil)
	if err != nil {
		t.Fatalf("build js_dts file: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen js_dts: %v", err)
	}
	sawJS := false
	for name, content := range out.Extra {
		if strings.HasSuffix(name, ".js") {
			sawJS = true
			for _, tsOnly := range []string{"as const", "satisfies"} {
				if strings.Contains(content, tsOnly) {
					t.Errorf("%s must be plain JavaScript but contains %q:\n%s", name, tsOnly, content)
				}
			}
			if !strings.Contains(content, "EByName") || !strings.Contains(content, "EByValue") {
				t.Errorf("%s must still carry the runtime maps:\n%s", name, content)
			}
		}
		if strings.HasSuffix(name, ".d.ts") && !strings.Contains(content, "readonly A: 0") {
			t.Errorf("%s must keep the readonly literal types in the .d.ts:\n%s", name, content)
		}
	}
	if !sawJS {
		t.Fatalf("expected a .js runtime file in %v", out.Extra)
	}
}
