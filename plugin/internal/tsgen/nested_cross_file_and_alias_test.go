package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

type probeResolver struct {
	files map[string]protoreflect.FileDescriptor
}

func (r probeResolver) FindFileByPath(p string) (protoreflect.FileDescriptor, error) {
	if fd, ok := r.files[p]; ok {
		return fd, nil
	}
	return nil, protoregistry.NotFound
}
func (r probeResolver) FindDescriptorByName(n protoreflect.FullName) (protoreflect.Descriptor, error) {
	var searchMsg func(m protoreflect.MessageDescriptor) protoreflect.Descriptor
	searchMsg = func(m protoreflect.MessageDescriptor) protoreflect.Descriptor {
		if m.FullName() == n {
			return m
		}
		for i := 0; i < m.Messages().Len(); i++ {
			if d := searchMsg(m.Messages().Get(i)); d != nil {
				return d
			}
		}
		for i := 0; i < m.Enums().Len(); i++ {
			if m.Enums().Get(i).FullName() == n {
				return m.Enums().Get(i)
			}
		}
		return nil
	}
	for _, fd := range r.files {
		for i := 0; i < fd.Messages().Len(); i++ {
			if d := searchMsg(fd.Messages().Get(i)); d != nil {
				return d, nil
			}
		}
		for i := 0; i < fd.Enums().Len(); i++ {
			if fd.Enums().Get(i).FullName() == n {
				return fd.Enums().Get(i), nil
			}
		}
	}
	return nil, protoregistry.NotFound
}

func msgOptsFor(opt *webpb.OptMessageOpts) *descriptorpb.MessageOptions {
	mo := &descriptorpb.MessageOptions{}
	proto.SetExtension(mo, webpb.E_MOpts, &webpb.MessageOpts{Opt: opt})
	return mo
}

func strField(name string, num int32, typeName string) *descriptorpb.FieldDescriptorProto {
	f := &descriptorpb.FieldDescriptorProto{
		Name: proto.String(name), Number: proto.Int32(num),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:  descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
	}
	if typeName != "" {
		f.TypeName = proto.String(typeName)
		f.Type = descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum()
	}
	return f
}

func TestTsNestedCrossFileExtends(t *testing.T) {
	outer := &descriptorpb.DescriptorProto{
		Name: proto.String("Outer"),
		NestedType: []*descriptorpb.DescriptorProto{{
			Name:  proto.String("Inner"),
			Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
		}},
	}
	fdA, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("ops.demo"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{outer},
	}, nil)
	if err != nil {
		t.Fatalf("build A: %v", err)
	}
	child := &descriptorpb.DescriptorProto{
		Name:    proto.String("Child"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Outer.Inner")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("w", 1, "")},
	}
	fdB, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("b.proto"), Package: proto.String("other"), Syntax: proto.String("proto3"),
		Dependency:  []string{"a.proto"},
		MessageType: []*descriptorpb.DescriptorProto{child},
	}, probeResolver{map[string]protoreflect.FileDescriptor{"a.proto": fdA}})
	if err != nil {
		t.Fatalf("build B: %v", err)
	}
	all := []protoreflect.FileDescriptor{fdA, fdB}
	ctx := tsgen.NewGeneratorContext(all, all)
	out, err := tsgen.NewGenerator().Generate(ctx, fdB)
	if err != nil {
		t.Fatalf("generate B: %v", err)
	}
	t.Logf("B output head:\n%s", out.MainTS)
	if strings.Contains(out.MainTS, `"./Outer"`) {
		t.Fatalf("nested extends must not import ./Outer module:\n%s", out.MainTS)
	}
	if !strings.Contains(out.MainTS, "ops_demo.Outer.Inner") {
		t.Fatalf("nested extends must reference ops_demo.Outer.Inner:\n%s", out.MainTS)
	}
}

func TestTsFromAliasDottedPackageEnumKey(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsFor(&webpb.OptMessageOpts{SubType: proto.String("kind")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("kind", 1, ".ops.demo.Kind")},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"ops.demo.Kind.KIND_A"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	kind := &descriptorpb.EnumDescriptorProto{
		Name: proto.String("Kind"),
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("KIND_A"), Number: proto.Int32(0)},
			{Name: proto.String("KIND_B"), Number: proto.Int32(1)},
		},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("d.proto"), Package: proto.String("ops.demo"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{base, sub},
		EnumType:    []*descriptorpb.EnumDescriptorProto{kind},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	ctx := tsgen.NewGeneratorContext([]protoreflect.FileDescriptor{fd}, []protoreflect.FileDescriptor{fd})
	files, err := (&tsgen.FromAliasGenerator{}).Generate(ctx)
	if err != nil {
		t.Fatalf("fromalias: %v", err)
	}
	var content string
	for _, c := range files {
		content += c
	}
	t.Logf("fromalias:\n%s", content)
	if strings.Contains(content, `"./ops"`) || strings.Contains(content, "ops.demo.Kind") {
		t.Fatalf("dotted package enum key must use namespace ref ops_demo.Kind.KIND_A:\n%s", content)
	}
	if !strings.Contains(content, "ops_demo.Kind.KIND_A") {
		t.Fatalf("expected ops_demo.Kind.KIND_A key:\n%s", content)
	}
}

func TestTsShortCrossFileSubValueUsesImportedRef(t *testing.T) {
	kind := &descriptorpb.EnumDescriptorProto{
		Name: proto.String("OtherKind"),
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("OK_A"), Number: proto.Int32(0)},
		},
	}
	fdEnum, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("e.proto"), Package: proto.String("other"), Syntax: proto.String("proto3"),
		EnumType: []*descriptorpb.EnumDescriptorProto{kind},
	}, nil)
	if err != nil {
		t.Fatalf("build enum: %v", err)
	}
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Super"),
		Options: msgOptsFor(&webpb.OptMessageOpts{SubType: proto.String("kind")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("kind", 1, ".other.OtherKind")},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Super"), SubValues: []string{"OtherKind.OK_A"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	fdB, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("b.proto"), Package: proto.String("main"), Syntax: proto.String("proto3"),
		Dependency:  []string{"e.proto"},
		MessageType: []*descriptorpb.DescriptorProto{base, sub},
	}, probeResolver{map[string]protoreflect.FileDescriptor{"e.proto": fdEnum}})
	if err != nil {
		t.Fatalf("build B: %v", err)
	}
	all := []protoreflect.FileDescriptor{fdEnum, fdB}
	ctx := tsgen.NewGeneratorContext(all, all)
	out, err := tsgen.NewGenerator().Generate(ctx, fdB)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	t.Logf("output:\n%s", out.MainTS)
	if strings.Contains(out.MainTS, "<OtherKind.OK_A>") || strings.Contains(out.MainTS, "<OtherKind.OK_A") {
		t.Fatalf("short cross-file sub_value must use imported ref:\n%s", out.MainTS)
	}
	if !strings.Contains(out.MainTS, "other.OtherKind.OK_A") {
		t.Fatalf("expected other.OtherKind.OK_A:\n%s", out.MainTS)
	}
}
