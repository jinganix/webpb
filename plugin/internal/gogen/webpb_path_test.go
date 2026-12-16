package gogen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/gogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func buildPathFile(t *testing.T) protoreflect.FileDescriptor {
	t.Helper()
	messageOpts := func(path string) *descriptorpb.MessageOptions {
		options := &descriptorpb.MessageOptions{}
		proto.SetExtension(options, webpb.E_MOpts, &webpb.MessageOpts{
			Opt: &webpb.OptMessageOpts{Method: proto.String("GET"), Path: proto.String(path)},
		})
		return options
	}
	protoFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("ops/demo/paths.proto"),
		Package: proto.String("ops.demo"),
		Syntax:  proto.String("proto2"),
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name:    proto.String("ById"),
				Options: messageOpts("/items/{id}"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{
						Label:    descriptorpb.FieldDescriptorProto_LABEL_REQUIRED.Enum(),
						Name:     proto.String("id"),
						Number:   proto.Int32(1),
						Type:     descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(),
						JsonName: proto.String("id"),
					},
				},
			},
			{
				Name:    proto.String("Literal"),
				Options: messageOpts("/lit?x=100%25"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{
						Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
						Name:     proto.String("note"),
						Number:   proto.Int32(1),
						Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
						JsonName: proto.String("note"),
					},
				},
			},
		},
	}
	fd, err := protodesc.NewFile(protoFile, nil)
	if err != nil {
		t.Fatalf("build descriptor: %v", err)
	}
	return fd
}

// A proto2 required int32 path field is a *int32 in Go; WebpbPath must render
// its value (via webpb.PathValue), not the pointer address fmt %v would print.
func TestGenerateWebpbPathDereferencesPointerFields(t *testing.T) {
	fd := buildPathFile(t)
	file, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{Package: "demopb"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !strings.Contains(file.Content, "Id *int32") {
		t.Fatalf("expected pointer Id field\n%s", file.Content)
	}
	if !strings.Contains(file.Content, "webpb.PathValue(m.Id)") {
		t.Fatalf("expected webpb.PathValue(m.Id) in WebpbPath\n%s", file.Content)
	}
	if !strings.Contains(file.Content, `webpb "github.com/jinganix/webpb/runtime/go"`) {
		t.Fatalf("expected runtime import for PathValue\n%s", file.Content)
	}
}

// A dotted accessor must not generate a direct m.Inner.Note access: Inner
// is a pointer that is nil until set, so the generated WebpbPath would
// panic. It must route through webpb.PathField instead.
func TestGenerateWebpbPathNestedAccessorUsesPathField(t *testing.T) {
	messageOpts := func(path string) *descriptorpb.MessageOptions {
		options := &descriptorpb.MessageOptions{}
		proto.SetExtension(options, webpb.E_MOpts, &webpb.MessageOpts{
			Opt: &webpb.OptMessageOpts{Method: proto.String("GET"), Path: proto.String(path)},
		})
		return options
	}
	protoFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("ops/demo/nested.proto"),
		Package: proto.String("ops.demo"),
		Syntax:  proto.String("proto2"),
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name: proto.String("Inner"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{
						Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
						Name:     proto.String("note"),
						Number:   proto.Int32(1),
						Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
						JsonName: proto.String("note"),
					},
				},
			},
			{
				Name:    proto.String("Outer"),
				Options: messageOpts("/x/{inner.note}"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{
						Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
						Name:     proto.String("inner"),
						Number:   proto.Int32(1),
						Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
						TypeName: proto.String(".ops.demo.Inner"),
						JsonName: proto.String("inner"),
					},
				},
			},
		},
	}
	fd, err := protodesc.NewFile(protoFile, nil)
	if err != nil {
		t.Fatalf("build descriptor: %v", err)
	}
	file, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{Package: "demopb"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !strings.Contains(file.Content, `webpb.PathField(m, "Inner.Note")`) {
		t.Fatalf("expected PathField nested accessor\n%s", file.Content)
	}
	if strings.Contains(file.Content, "m.Inner.Note") {
		t.Fatalf("generated code dereferences possibly-nil Inner directly\n%s", file.Content)
	}
}

// allow_alias enums declare two names for one number; the generated Names
// map must dedupe by number or it has duplicate keys and does not compile.
func TestGenerateEnumAllowAliasDedupesNamesMap(t *testing.T) {
	protoFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("ops/demo/status.proto"),
		Package: proto.String("ops.demo"),
		Syntax:  proto.String("proto3"),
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
	file, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{Package: "demopb"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if strings.Count(file.Content, "Status_STATUS_UNSPECIFIED:") != 1 {
		t.Fatalf("expected first name for number 0 exactly once as a map key\n%s", file.Content)
	}
	if strings.Contains(file.Content, "Status_STATUS_UNKNOWN:") {
		t.Fatalf("duplicate-number enum name leaked into Names map\n%s", file.Content)
	}
}

// A literal percent with no placeholders takes the no-Sprintf branch; the
// %% escaping for Sprintf must not leak into the returned path.
func TestGenerateWebpbPathLiteralPercentWithoutArgs(t *testing.T) {
	fd := buildPathFile(t)
	file, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{Package: "demopb"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !strings.Contains(file.Content, `return "/lit" + webpb.JoinQuery("?", "x=100%25")`) {
		t.Fatalf("expected literal percent path\n%s", file.Content)
	}
	if strings.Contains(file.Content, "100%%25") {
		t.Fatalf("double-escaped percent leaked into generated path\n%s", file.Content)
	}
}
