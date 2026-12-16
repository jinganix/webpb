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

// In js_dts mode the package module re-exports the discriminator enum
// type-only (the .js split file carries only the Values arrays), so a
// subtype registration of the form Base.fromAliases[demo.Kind.KIND_A]
// is a TS2339 compile error and a TypeError when the FromAlias module
// loads. The registration must use the wire value as a literal key.
func TestTsJsDtsSubtypeDiscriminatorRegistersLiteralKey(t *testing.T) {
	kindField := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("kind"), Number: proto.Int32(1),
		Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(),
		TypeName: proto.String(".p.Kind"),
	}
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsFor(&webpb.OptMessageOpts{SubType: proto.String("kind")}),
		Field:   []*descriptorpb.FieldDescriptorProto{kindField},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("ChildA"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("p.Base"), SubValues: []string{"Kind.KIND_A"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("extra_a", 2, "")},
	}
	kind := &descriptorpb.EnumDescriptorProto{
		Name: proto.String("Kind"),
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("KIND_UNSPECIFIED"), Number: proto.Int32(0)},
			{Name: proto.String("KIND_A"), Number: proto.Int32(1)},
		},
	}
	fileOpts := &descriptorpb.FileOptions{}
	proto.SetExtension(fileOpts, webpb.E_FOpts, &webpb.FileOpts{
		Ts: &webpb.TsFileOpts{EnumEmitMode: proto.String("js_dts")},
	})
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		Options:     fileOpts,
		MessageType: []*descriptorpb.DescriptorProto{base, sub},
		EnumType:    []*descriptorpb.EnumDescriptorProto{kind},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	files, err := (&tsgen.FromAliasGenerator{}).Generate(tsgen.NewGeneratorContext(all, all))
	if err != nil {
		t.Fatalf("from alias: %v", err)
	}
	content, ok := files["BaseFromAlias.ts"]
	if !ok {
		t.Fatalf("expected BaseFromAlias.ts, got %v", files)
	}
	if strings.Contains(content, "Kind.KIND_A") {
		t.Fatalf("js_dts discriminator must not read a member of the type-only enum:\n%s", content)
	}
	if !strings.Contains(content, `fromAliases["1"]`) {
		t.Fatalf("js_dts discriminator must register the numeric wire key 1:\n%s", content)
	}
}
