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

// Two subtypes claiming allow_alias members KIND_A and KIND_A_ALIAS
// (both number 1) register the same runtime key "1": Ref.KIND_A and
// Ref.KIND_A_ALIAS are different expressions, so keying the duplicate
// check on expression text let the second assignment silently
// overwrite the first. The Go generator rejects this shape; TS must
// reject it too. A single subtype claiming a numeric member registers
// both the number and the member name (protojson wire form), matching
// the Go registry and the Java @WebpbSubValue pair.
func TestTsAllowAliasSubtypeDiscriminatorDuplicateRejected(t *testing.T) {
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
	mkSub := func(name, value string) *descriptorpb.DescriptorProto {
		return &descriptorpb.DescriptorProto{
			Name:    proto.String(name),
			Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("p.Base"), SubValues: []string{value}}),
			Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("v", 2, "")},
		}
	}
	kind := &descriptorpb.EnumDescriptorProto{
		Name:    proto.String("Kind"),
		Options: &descriptorpb.EnumOptions{AllowAlias: proto.Bool(true)},
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("KIND_UNSPECIFIED"), Number: proto.Int32(0)},
			{Name: proto.String("KIND_A"), Number: proto.Int32(1)},
			{Name: proto.String("KIND_A_ALIAS"), Number: proto.Int32(1)},
		},
	}
	fd, err := protodescNewFile("a.proto", "p", []*descriptorpb.DescriptorProto{base, mkSub("ChildA", "Kind.KIND_A"), mkSub("ChildB", "Kind.KIND_A_ALIAS")}, []*descriptorpb.EnumDescriptorProto{kind})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	if _, err := (&tsgen.FromAliasGenerator{}).Generate(tsgen.NewGeneratorContext(all, all)); err == nil {
		t.Fatal("duplicate numeric discriminator 1 (KIND_A/KIND_A_ALIAS) must be rejected instead of silently overwriting fromAliases[1]")
	}

	fd2, err := protodescNewFile("b.proto", "p", []*descriptorpb.DescriptorProto{base, mkSub("ChildA", "Kind.KIND_A")}, []*descriptorpb.EnumDescriptorProto{kind})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all2 := []protoreflect.FileDescriptor{fd2}
	files, err := (&tsgen.FromAliasGenerator{}).Generate(tsgen.NewGeneratorContext(all2, all2))
	if err != nil {
		t.Fatalf("single numeric subtype: %v", err)
	}
	content := files["BaseFromAlias.ts"]
	if !strings.Contains(content, `fromAliases["KIND_A"]`) {
		t.Fatalf("numeric discriminator must also register its member name:\n%s", content)
	}
}
