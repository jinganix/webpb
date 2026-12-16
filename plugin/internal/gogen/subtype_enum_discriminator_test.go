package gogen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/gogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Subtype dispatch (BaseFromAliasAny) uses fmt.Sprint, so a file with
// subtypes but no path placeholders must still import fmt — otherwise
// the generated Go does not compile.
func TestGoSubtypeDispatchImportsFmt(t *testing.T) {
	kind := msgField("kind", 1, "")
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsP(&webpb.OptMessageOpts{SubType: proto.String("kind")}),
		Field:   []*descriptorpb.FieldDescriptorProto{kind},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"a"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	fd := goFile(base, sub)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, "fmt.Sprint(") {
		t.Fatalf("expected fmt.Sprint dispatch in output:\n%s", out.Content)
	}
	if !strings.Contains(out.Content, `"fmt"`) {
		t.Fatalf("subtype dispatch file must import fmt:\n%s", out.Content)
	}
}

func goEnumFile(t *testing.T, msg *descriptorpb.DescriptorProto, sub *descriptorpb.DescriptorProto, enum *descriptorpb.EnumDescriptorProto) protoreflect.FileDescriptor {
	t.Helper()
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{msg, sub},
		EnumType:    []*descriptorpb.EnumDescriptorProto{enum},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return fd
}

func strEnumField(name string, num int32, typeName string) *descriptorpb.FieldDescriptorProto {
	f := msgField(name, num, typeName)
	f.Type = descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum()
	return f
}

// For an enum discriminator, a sub_value spelled "Kind.KIND_A" must
// register under the keys alias-form dispatch produces — the numeric
// value "1" (decoded JSON) and the member name "KIND_A" (fmt.Sprint of
// the named enum via its String method, as produced by ToAlias) — not
// the literal "Kind.KIND_A", which no payload carries.
func TestGoEnumDiscriminatorSubValueRegistersNumericAndNameKeys(t *testing.T) {
	kindEnum := &descriptorpb.EnumDescriptorProto{Name: proto.String("Kind"), Value: []*descriptorpb.EnumValueDescriptorProto{
		{Name: proto.String("KIND_UNSPEC"), Number: proto.Int32(0)},
		{Name: proto.String("KIND_A"), Number: proto.Int32(1)},
	}}
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsP(&webpb.OptMessageOpts{SubType: proto.String("kind")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strEnumField("kind", 1, ".p.Kind")},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"Kind.KIND_A"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	fd := goEnumFile(t, base, sub, kindEnum)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Contains(out.Content, `Register("Base", "Kind.KIND_A"`) {
		t.Fatalf("enum sub_value must not register under its literal dotted spelling:\n%s", out.Content)
	}
	if !strings.Contains(out.Content, `Register("Base", "1"`) {
		t.Fatalf("enum sub_value must register under its numeric key:\n%s", out.Content)
	}
	if !strings.Contains(out.Content, `Register("Base", "KIND_A"`) {
		t.Fatalf("enum sub_value must register under its member-name key (String() form):\n%s", out.Content)
	}
}
