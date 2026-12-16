package tsgen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// A scalar-only message (no aliases, no nested message fields) used
// to generate `return this` from toWebpbAlias: the wire form then
// aliasing the live instance, so mutating the returned object
// mutated the message, and Object.keys(wire) leaked the generated
// webpbMeta function property that aliased messages drop via
// Webpb.toAlias. The wire form must be a data-only copy like every
// other branch (and like Go ToAlias).
func TestTsToWebpbAliasWithoutAliasesReturnsCopy(t *testing.T) {
	msg := &descriptorpb.DescriptorProto{Name: proto.String("Scalar"), Field: []*descriptorpb.FieldDescriptorProto{
		tsStrField("name", 1, ""),
		tsStrField("tags", 2, ""),
	}}
	msg.Field[1].Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{msg}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Contains(out.MainTS, "return this;") {
		t.Fatalf("toWebpbAlias must not return the live instance:\n%s", out.MainTS)
	}
	if !strings.Contains(out.MainTS, "return Webpb.toAlias(this, {});") {
		t.Fatalf("toWebpbAlias without aliases must return a Webpb.toAlias copy:\n%s", out.MainTS)
	}
}
