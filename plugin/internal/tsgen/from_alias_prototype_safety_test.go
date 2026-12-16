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

// fromAlias must copy the sanitized record through Webpb.assign (which
// drops __proto__/constructor/prototype keys), not Object.assign: with
// raw input data a "__proto__" key would replace the new instance's
// prototype (breaking instanceof and every method) instead of being
// ignored like in the constructor path.
func TestTsFromAliasCopiesViaAssignNotObjectAssign(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"), Field: []*descriptorpb.FieldDescriptorProto{
		tsStrField("v", 1, ""),
	}}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), Field: []*descriptorpb.FieldDescriptorProto{
		tsStrField("inner", 1, ".p.Inner"),
	}}
	outer.Field[0].Type = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{inner, outer}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Contains(out.MainTS, "Object.assign") {
		t.Fatalf("generated fromAlias must not use Object.assign on input data:\n%s", out.MainTS)
	}
	if !strings.Contains(out.MainTS, "Webpb.assign(p, result,") {
		t.Fatalf("generated fromAlias must copy via Webpb.assign:\n%s", out.MainTS)
	}
}

// The subtype registry must have a null prototype: the discriminator
// value comes from input data, and with a plain {} a value like
// "toString", "constructor" or "__proto__" would resolve through
// Object.prototype (returning a string/object instead of falling back
// to the base type, or throwing for __proto__).
func TestTsFromAliasesRegistryHasNullPrototype(t *testing.T) {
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
	if !strings.Contains(out.MainTS, "Object.create(null)") {
		t.Fatalf("fromAliases registry must use a null-prototype object:\n%s", out.MainTS)
	}
}
