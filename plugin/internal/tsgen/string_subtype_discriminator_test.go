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

func subtypeMsg(name string, opt *webpb.OptMessageOpts, fields ...*descriptorpb.FieldDescriptorProto) *descriptorpb.DescriptorProto {
	return &descriptorpb.DescriptorProto{
		Name:    proto.String(name),
		Options: msgOptsFor(opt),
		Field:   fields,
	}
}

// A string discriminator must make the base generic over string so a
// child's literal type argument (`extends Base<"child">`) compiles
// (TS2315 otherwise), and an unresolvable sub_value against an enum
// base must not emit a string type argument the enum constraint
// rejects (TS2344). Runtime dispatch by raw sub_value is unaffected.
func TestTsStringSubTypeDiscriminatorIsGeneric(t *testing.T) {
	base := subtypeMsg("Base", &webpb.OptMessageOpts{SubType: proto.String("kind")}, tsStrField("kind", 1, ""))
	child := subtypeMsg("Child", &webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"child"}}, tsStrField("extra", 1, ""))
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{base, child},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	main := out.MainTS
	if !strings.Contains(main, "class Base<T extends string = string>") {
		t.Fatalf("string-discriminator base must be generic over string:\n%s", main)
	}
	if !strings.Contains(main, `extends Base<"child">`) {
		t.Fatalf("child must narrow with the literal discriminator:\n%s", main)
	}
}

func TestTsUnresolvableSubValueOnEnumBaseOmitsTypeArgument(t *testing.T) {
	kind := tsEnum("Kind", "KIND_UNSPECIFIED", "KIND_A")
	base := subtypeMsg("Base", &webpb.OptMessageOpts{SubType: proto.String("kind")}, enumField("kind", 1, ".p.Kind", "KIND_UNSPECIFIED"))
	child := subtypeMsg("Child", &webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"bogus"}}, tsStrField("extra", 1, ""))
	good := subtypeMsg("Good", &webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"Kind.KIND_A"}}, tsStrField("extra", 1, ""))
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"),
		EnumType:    []*descriptorpb.EnumDescriptorProto{kind},
		MessageType: []*descriptorpb.DescriptorProto{base, child, good},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	main := out.MainTS
	if strings.Contains(main, `Base<"bogus">`) || strings.Contains(main, `IBase<"bogus">`) {
		t.Fatalf("unresolvable sub_value must not become a type argument on an enum base:\n%s", main)
	}
	if !strings.Contains(main, "extends Base<Kind.KIND_A>") {
		t.Fatalf("resolvable enum sub_value must keep its type argument:\n%s", main)
	}
}
