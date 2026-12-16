package javagen

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/testutil"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestEnumGeneratorGenerate(t *testing.T) {
	ctx, err := testutil.CreateContext("proto3_core_codegen")
	if err != nil {
		t.Fatalf("create context: %v", err)
	}
	generator, err := NewEnumGenerator(ctx.TargetDescriptors[0])
	if err != nil {
		t.Fatalf("NewEnumGenerator: %v", err)
	}
	for i := 0; i < ctx.TargetDescriptors[0].Enums().Len(); i++ {
		enum := ctx.TargetDescriptors[0].Enums().Get(i)
		for _, tmpl := range []string{"enum", "enum.names", "enum.values"} {
			content, err := generator.Generate(enum, tmpl)
			if err != nil {
				t.Fatalf("Generate %s/%s: %v", enum.Name(), tmpl, err)
			}
			if content == "" {
				t.Fatalf("expected content for %s/%s", enum.Name(), tmpl)
			}
		}
	}
}

func TestEnumGeneratorGenerateFromAllGoldenDumps(t *testing.T) {
	for _, dump := range []string{
		"proto2_core_codegen",
		"proto2_enumeration",
		"proto2_message_extends",
		"proto3_core_codegen",
		"proto3_enumeration",
		"proto3_generator_options",
		"proto3_message_extends",
		"proto3_imports",
	} {
		dump := dump
		t.Run(dump, func(t *testing.T) {
			ctx, err := testutil.CreateContext(dump)
			if err != nil {
				t.Fatalf("create context: %v", err)
			}
			for _, fd := range ctx.TargetDescriptors {
				generator, err := NewEnumGenerator(fd)
				if err != nil {
					t.Fatalf("NewEnumGenerator: %v", err)
				}
				for i := 0; i < fd.Enums().Len(); i++ {
					if _, err := generator.Generate(fd.Enums().Get(i), "enum"); err != nil {
						t.Fatalf("Generate: %v", err)
					}
				}
			}
		})
	}
}

func TestEnumGeneratorGetImplements(t *testing.T) {
	ctx, err := testutil.CreateContext("proto3_core_codegen")
	if err != nil {
		t.Fatalf("create context: %v", err)
	}
	generator, err := NewEnumGenerator(ctx.TargetDescriptors[0])
	if err != nil {
		t.Fatalf("NewEnumGenerator: %v", err)
	}
	for i := 0; i < ctx.TargetDescriptors[0].Enums().Len(); i++ {
		enum := ctx.TargetDescriptors[0].Enums().Get(i)
		if enum.Name() != "Test5" {
			continue
		}
		for _, tmpl := range []string{"enum", "enum.names", "enum.values"} {
			if _, err := generator.Generate(enum, tmpl); err != nil {
				t.Fatalf("Generate %s: %v", tmpl, err)
			}
		}
		return
	}
	t.Fatal("expected Test5 enum")
}

func TestEnumGeneratorGenerateImplementsTemplate(t *testing.T) {
	ctx, err := testutil.CreateContext("proto3_core_codegen")
	if err != nil {
		t.Fatalf("create context: %v", err)
	}
	generator, err := NewEnumGenerator(ctx.TargetDescriptors[0])
	if err != nil {
		t.Fatalf("NewEnumGenerator: %v", err)
	}
	for i := 0; i < ctx.TargetDescriptors[0].Enums().Len(); i++ {
		enum := ctx.TargetDescriptors[0].Enums().Get(i)
		if enum.Name() != "Test5" {
			continue
		}
		if _, err := generator.Generate(enum, "enum.values"); err != nil {
			t.Fatalf("Generate enum.values: %v", err)
		}
		return
	}
	t.Fatal("expected Test5 enum")
}

func TestGetAnnotationsReturnsErrorForInvalidAnnotation(t *testing.T) {
	ctx, err := testutil.CreateContext("proto3_core_codegen")
	if err != nil {
		t.Fatalf("create context: %v", err)
	}
	lookup, err := GetLookup(ctx.TargetDescriptors[0])
	if err != nil {
		t.Fatalf("GetLookup: %v", err)
	}
	generator := &EnumGenerator{
		fileDescriptor: ctx.TargetDescriptors[0],
		imports:        NewImports(GetJavaPackage(ctx.TargetDescriptors[0]), lookup, ctx.TargetDescriptors[0], nil),
		webpbOpts:      &webpb.JavaFileOpts{Annotation: []string{"@Bad(class..name)"}},
		fileOpts:       &webpb.JavaFileOpts{},
	}
	enum := ctx.TargetDescriptors[0].Enums().Get(0)
	if _, err := generator.getAnnotations(enum); err == nil {
		t.Fatal("expected annotation import error")
	}
	if _, err := generator.Generate(enum, "enum"); err == nil {
		t.Fatal("expected generate error for invalid annotation")
	}
}

func TestNewEnumGeneratorReturnsErrorWhenLookupFails(t *testing.T) {
	ctx, err := testutil.CreateContext("proto3_errors")
	if err != nil {
		t.Fatalf("create context: %v", err)
	}
	for _, fd := range ctx.Descriptors {
		if _, err := NewEnumGenerator(fd); err != nil {
			return
		}
	}
	t.Fatal("expected lookup error for bad java import")
}

func TestGetEnumValueUsesStringNameWhenValueMissing(t *testing.T) {
	ctx, err := testutil.CreateContext("proto3_core_codegen")
	if err != nil {
		t.Fatalf("create context: %v", err)
	}
	generator, err := NewEnumGenerator(ctx.TargetDescriptors[0])
	if err != nil {
		t.Fatalf("NewEnumGenerator: %v", err)
	}
	for i := 0; i < ctx.TargetDescriptors[0].Enums().Len(); i++ {
		enum := ctx.TargetDescriptors[0].Enums().Get(i)
		if enum.Name() != "Test3" {
			continue
		}
		value := generator.getEnumValue(enum, enum.Values().Get(0))
		if value != `"test3_1"` {
			t.Fatalf("getEnumValue = %q, want %q", value, `"test3_1"`)
		}
		return
	}
	t.Fatal("expected Test3 enum")
}

func TestGetEnumValueUsesExplicitOptValue(t *testing.T) {
	ctx, err := testutil.CreateContext("proto3_core_codegen")
	if err != nil {
		t.Fatalf("create context: %v", err)
	}
	generator, err := NewEnumGenerator(ctx.TargetDescriptors[0])
	if err != nil {
		t.Fatalf("NewEnumGenerator: %v", err)
	}
	for i := 0; i < ctx.TargetDescriptors[0].Enums().Len(); i++ {
		enum := ctx.TargetDescriptors[0].Enums().Get(i)
		if enum.Name() != "Test5" {
			continue
		}
		value := generator.getEnumValue(enum, enum.Values().Get(0))
		if value != `"text1"` {
			t.Fatalf("getEnumValue = %q, want %q", value, `"text1"`)
		}
		return
	}
	t.Fatal("expected Test5 enum")
}

func TestEnumGeneratorReturnsErrorForUnknownTemplate(t *testing.T) {
	ctx, err := testutil.CreateContext("proto3_core_codegen")
	if err != nil {
		t.Fatalf("create context: %v", err)
	}
	generator, err := NewEnumGenerator(ctx.TargetDescriptors[0])
	if err != nil {
		t.Fatalf("NewEnumGenerator: %v", err)
	}
	enum := ctx.TargetDescriptors[0].Enums().Get(0)
	if _, err := generator.Generate(enum, "missing-template"); err == nil {
		t.Fatal("expected error for unknown template")
	}
}

func TestEnumGeneratorGenerateFromEnumerationDump(t *testing.T) {
	ctx, err := testutil.CreateContext("proto3_enumeration")
	if err != nil {
		t.Fatalf("create context: %v", err)
	}
	for _, fd := range ctx.TargetDescriptors {
		generator, err := NewEnumGenerator(fd)
		if err != nil {
			t.Fatalf("NewEnumGenerator: %v", err)
		}
		for i := 0; i < fd.Enums().Len(); i++ {
			enum := fd.Enums().Get(i)
			if _, err := generator.Generate(enum, "enum"); err != nil {
				t.Fatalf("Generate %s: %v", enum.Name(), err)
			}
		}
	}
}

func TestEnumGeneratorAllowAliasDedupesSwitchCases(t *testing.T) {
	protoFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("Status.proto"),
		Package: proto.String("statusproto"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{JavaPackage: proto.String("statusproto")},
		EnumType: []*descriptorpb.EnumDescriptorProto{
			{
				Name:    proto.String("Status"),
				Options: &descriptorpb.EnumOptions{AllowAlias: proto.Bool(true)},
				Value: []*descriptorpb.EnumValueDescriptorProto{
					{Name: proto.String("STATUS_UNSPECIFIED"), Number: proto.Int32(0)},
					{Name: proto.String("STATUS_UNKNOWN"), Number: proto.Int32(0)},
					{Name: proto.String("STATUS_ON"), Number: proto.Int32(1)},
				},
			},
		},
	}
	fd, err := protodesc.NewFile(protoFile, nil)
	if err != nil {
		t.Fatalf("build descriptor: %v", err)
	}
	generator, err := NewEnumGenerator(fd)
	if err != nil {
		t.Fatalf("NewEnumGenerator: %v", err)
	}
	content, err := generator.Generate(fd.Enums().Get(0), "enum")
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if strings.Count(content, "case 0:") != 1 {
		t.Fatalf("expected exactly one switch case for value 0 (duplicate labels do not compile)\\n%s", content)
	}
	if !strings.Contains(content, "STATUS_UNKNOWN(0)") {
		t.Fatalf("expected alias constant retained\\n%s", content)
	}
}

func TestMessageGeneratorNestedEnum(t *testing.T) {
	protoFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("N.proto"),
		Package: proto.String("nestproto"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{JavaPackage: proto.String("nestproto")},
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name: proto.String("M"),
				EnumType: []*descriptorpb.EnumDescriptorProto{
					{
						Name: proto.String("Kind"),
						Value: []*descriptorpb.EnumValueDescriptorProto{
							{Name: proto.String("KIND_UNSPECIFIED"), Number: proto.Int32(0)},
							{Name: proto.String("KIND_A"), Number: proto.Int32(1)},
						},
					},
				},
				Field: []*descriptorpb.FieldDescriptorProto{
					{
						Name:     proto.String("kind"),
						Number:   proto.Int32(1),
						Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
						Type:     descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(),
						TypeName: proto.String(".nestproto.M.Kind"),
						JsonName: proto.String("kind"),
					},
				},
			},
		},
	}
	fd, err := protodesc.NewFile(protoFile, nil)
	if err != nil {
		t.Fatalf("build descriptor: %v", err)
	}
	gen, err := NewMessageGenerator(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("NewMessageGenerator: %v", err)
	}
	content, err := gen.Generate(fd.Messages().Get(0))
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(content, "public enum Kind") {
		t.Fatalf("expected nested enum Kind in message output\\n%s", content)
	}
	if !strings.Contains(content, "M.Kind kind") {
		t.Fatalf("expected field typed M.Kind\\n%s", content)
	}
}
