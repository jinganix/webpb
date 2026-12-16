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

// The constructor conversion loop used to walk only the message's
// own (and augment) fields, so a subclass create() left inherited
// message fields as the plain interface objects assign() copied,
// while the parent's own create() converted them to instances and
// fromAlias converted them in both. Inherited fields must convert
// in the subclass constructor too.
func TestTsConstructorConvertsInheritedMessageFields(t *testing.T) {
	kid := &descriptorpb.DescriptorProto{Name: proto.String("Kid"), Field: []*descriptorpb.FieldDescriptorProto{tsStrField("name", 1, "")}}
	base := &descriptorpb.DescriptorProto{
		Name: proto.String("Base"),
		Field: []*descriptorpb.FieldDescriptorProto{
			tsStrField("kid", 1, ".p.Kid"),
		},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base")}),
		Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("extra", 2, "")},
	}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{kid, base, sub}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	subIdx := strings.Index(out.MainTS, "export class Sub")
	if subIdx < 0 {
		t.Fatalf("no Sub class generated:\n%s", out.MainTS)
	}
	subBody := out.MainTS[subIdx:]
	if !strings.Contains(subBody, "this.kid = Kid.create(p.kid)") {
		t.Fatalf("subclass constructor must convert inherited kid field:\n%s", subBody)
	}
}
