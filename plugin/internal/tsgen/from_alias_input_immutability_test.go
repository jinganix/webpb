package tsgen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// A message with nested message fields but no field aliases used to
// generate `const p = data as Record<...>` and then assign the
// converted nested values back into p — mutating the caller's input
// object (and throwing a TypeError on frozen input in strict mode).
// The alias branch already copied through Webpb.toAlias; the
// no-alias branch must copy the same way.
func TestTsFromAliasWithoutAliasesDoesNotMutateInput(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"), Field: []*descriptorpb.FieldDescriptorProto{
		tsStrField("v", 1, ""),
	}}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), Field: []*descriptorpb.FieldDescriptorProto{
		tsStrField("inner", 1, ".p.Inner"),
		tsStrField("kids", 2, ".p.Inner"),
	}}
	outer.Field[0].Type = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
	outer.Field[1].Type = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
	outer.Field[1].Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{inner, outer}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Contains(out.MainTS, "const p = data as Record<string, unknown>") {
		t.Fatalf("fromAlias must not alias the caller's input object:\n%s", out.MainTS)
	}
	if !strings.Contains(out.MainTS, "Webpb.toAlias(data, {}) as Record<string, unknown>") {
		t.Fatalf("fromAlias without aliases must copy input via Webpb.toAlias:\n%s", out.MainTS)
	}
}
