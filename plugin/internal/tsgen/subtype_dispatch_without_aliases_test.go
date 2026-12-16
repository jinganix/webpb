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

// A subtype base with only scalar fields (no aliases, no nested-message
// fields) takes the plain fromAlias branch; that branch must still
// dispatch through fromAliases or Base.fromAlias({type:"x"}) silently
// returns a Base instead of the registered Sub.
func TestTsSubtypeDispatchWithoutAliasesOrNestedFields(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsFor(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("type", 1, "")},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("v", 1, "")},
	}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{base, sub}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.MainTS, `this.fromAliases[(data as Record<string, string>)?.["type"]]?.(data)`) {
		t.Fatalf("base fromAlias must dispatch to subtypes:\n%s", out.MainTS)
	}
}
