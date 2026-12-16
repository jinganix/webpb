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

// Omitted fields are excluded from the constructor assign, so
// create() drops them; fromAlias assigned without excludes,
// resurrecting omitted wire fields onto the instance (and leaking
// them back out through toWebpbAlias). Both paths must exclude the
// same field list.
func TestTsFromAliasExcludesOmittedFieldsLikeConstructor(t *testing.T) {
	secret := fieldOpts(tsStrField("secret", 2, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Omitted: proto.Bool(true)}})
	kid := &descriptorpb.DescriptorProto{Name: proto.String("Kid"), Field: []*descriptorpb.FieldDescriptorProto{tsStrField("name", 1, "")}}
	msg := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{
		tsStrField("keep", 1, ""),
		secret,
		bytesField("hidden_blob", 3),
		tsStrField("kid", 4, ".p.Kid"),
	}}
	msg.Field[2].Options = func() *descriptorpb.FieldOptions {
		o := &descriptorpb.FieldOptions{}
		proto.SetExtension(o, webpb.E_Opts, &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Omitted: proto.Bool(true)}})
		return o
	}()
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{kid, msg}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.MainTS, `Webpb.assign(p, result, ["secret", "hidden_blob"])`) {
		t.Fatalf("fromAlias must exclude omitted fields like the constructor:\n%s", out.MainTS)
	}
}

// A parent message's omitted fields must stay excluded on subclass
// instances: the subclass constructor assign copies input keys onto
// the instance, so without the inherited names a wire/create secret
// field resurrects on the subclass even though the parent drops it.
// A child field reusing the omitted name is a kept member and must
// remain assignable.
func TestTsInheritedOmittedFieldsStayExcludedOnSubclass(t *testing.T) {
	baseSecret := fieldOpts(tsStrField("secret", 2, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Omitted: proto.Bool(true)}})
	baseToken := fieldOpts(tsStrField("token", 3, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Omitted: proto.Bool(true)}})
	base := &descriptorpb.DescriptorProto{Name: proto.String("Base"), Field: []*descriptorpb.FieldDescriptorProto{
		tsStrField("keep", 1, ""), baseSecret, baseToken,
	}}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base")}),
		Field: []*descriptorpb.FieldDescriptorProto{
			tsStrField("secret", 4, ""),
			tsStrField("extra", 5, ""),
		},
	}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{base, sub}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if got := strings.Count(out.MainTS, `["secret", "token"]`); got != 1 {
		t.Fatalf("only the base class must exclude both omitted fields, got %d:\n%s", got, out.MainTS)
	}
	if !strings.Contains(out.MainTS, `["token"]`) {
		t.Fatalf("subclass must exclude inherited omitted token but keep its own secret field:\n%s", out.MainTS)
	}
}
