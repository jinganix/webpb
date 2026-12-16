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

func TestTsAllowAliasJsDtsByValueDedupes(t *testing.T) {
	fileOpts := &descriptorpb.FileOptions{}
	proto.SetExtension(fileOpts, webpb.E_FOpts, &webpb.FileOpts{Ts: &webpb.TsFileOpts{
		DefaultConstEnum: proto.Bool(true),
		EnumAutoAlias:    proto.Bool(false),
		EnumByValue:      proto.Bool(true),
		EnumEmitMode:     proto.String("js_dts"),
	}})
	enum := &descriptorpb.EnumDescriptorProto{
		Name:    proto.String("Kind"),
		Options: &descriptorpb.EnumOptions{AllowAlias: proto.Bool(true)},
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("KIND_A"), Number: proto.Int32(1)},
			{Name: proto.String("KIND_B"), Number: proto.Int32(1)},
		},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"),
		Options:  fileOpts,
		EnumType: []*descriptorpb.EnumDescriptorProto{enum},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	dts := out.Extra["Kind.d.ts"]
	if strings.Count(dts, "readonly 1:") != 1 {
		t.Fatalf("duplicate ByValue keys must dedupe (TS2300):\n%s", dts)
	}
	if !strings.Contains(dts, `readonly 1: "KIND_A";`) {
		t.Fatalf("first alias name must win:\n%s", dts)
	}
}
