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

// Parent toWebpbAlias used to convert nested fields a second time
// after Webpb.toAlias had already deep-converted them to plain
// alias objects, calling .toWebpbAlias() on a plain object and
// throwing "is not a function" whenever the nested message had its
// own aliases (or, after the identity-return removal, any nested
// message at all). Nested conversion belongs to Webpb.toAlias only.
func TestTsToWebpbAliasDoesNotReconvertNestedFields(t *testing.T) {
	child := &descriptorpb.DescriptorProto{Name: proto.String("Child"), Field: []*descriptorpb.FieldDescriptorProto{
		fieldOpts(tsStrField("name", 1, ""), &webpb.FieldOpts{Ts: &webpb.TsFieldOpts{Alias: proto.String("n_")}}),
	}}
	childField := fieldOpts(tsStrField("child", 2, ".p.Child"), &webpb.FieldOpts{Ts: &webpb.TsFieldOpts{Alias: proto.String("c_")}})
	parent := &descriptorpb.DescriptorProto{Name: proto.String("Parent"), Field: []*descriptorpb.FieldDescriptorProto{childField}}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{child, parent}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Contains(out.MainTS, `.toWebpbAlias())`) || strings.Contains(out.MainTS, `x.toWebpbAlias()`) {
		t.Fatalf("toWebpbAlias must not re-convert nested fields after Webpb.toAlias:\n%s", out.MainTS)
	}
	if !strings.Contains(out.MainTS, "Webpb.toAlias(this, {") {
		t.Fatalf("parent toWebpbAlias must go through Webpb.toAlias:\n%s", out.MainTS)
	}
}
