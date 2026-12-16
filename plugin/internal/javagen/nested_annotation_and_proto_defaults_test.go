package javagen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/javagen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestJavaNestedAnnotationValueImported(t *testing.T) {
	fieldOpts := &descriptorpb.FieldOptions{}
	proto.SetExtension(fieldOpts, webpb.E_Opts, &webpb.FieldOpts{
		Java: &webpb.JavaFieldOpts{Annotation: []string{"@Outer(@Inner)"}},
	})
	msg := &descriptorpb.DescriptorProto{
		Name: proto.String("M"),
		Field: []*descriptorpb.FieldDescriptorProto{{
			Name: proto.String("v"), Number: proto.Int32(1),
			Label:   descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:    descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			Options: fieldOpts,
		}},
	}
	fileOpts := &descriptorpb.FileOptions{JavaPackage: proto.String("test.x")}
	proto.SetExtension(fileOpts, webpb.E_FOpts, &webpb.FileOpts{
		Java: &webpb.JavaFileOpts{Import: []string{"com.example.Outer", "com.example.Inner"}},
	})
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("m.proto"), Package: proto.String("pm"), Syntax: proto.String("proto3"),
		Options:     fileOpts,
		MessageType: []*descriptorpb.DescriptorProto{msg},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	g, err := javagen.NewMessageGenerator(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("msggen: %v", err)
	}
	out, err := g.Generate(fd.Messages().Get(0))
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	t.Logf("out:\n%s", out)
	if !strings.Contains(out, "import com.example.Inner;") {
		t.Fatalf("nested annotation value must be imported:\n%s", out)
	}
}

func TestJavaProtoDefaultsEmitted(t *testing.T) {
	mk := func(name string, num int32, typ descriptorpb.FieldDescriptorProto_Type, def string) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{
			Name: proto.String(name), Number: proto.Int32(num),
			Label:        descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:         typ.Enum(),
			DefaultValue: proto.String(def),
		}
	}
	kind := &descriptorpb.EnumDescriptorProto{
		Name: proto.String("Kind"),
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("KIND_A"), Number: proto.Int32(0)},
			{Name: proto.String("KIND_B"), Number: proto.Int32(1)},
		},
	}
	enumField := mk("kind", 5, descriptorpb.FieldDescriptorProto_TYPE_ENUM, "KIND_B")
	enumField.TypeName = proto.String(".pm.Kind")
	msg := &descriptorpb.DescriptorProto{
		Name: proto.String("M"),
		Field: []*descriptorpb.FieldDescriptorProto{
			mk("name", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "hi"),
			mk("count", 2, descriptorpb.FieldDescriptorProto_TYPE_INT64, "42"),
			mk("score", 3, descriptorpb.FieldDescriptorProto_TYPE_FLOAT, "1.5"),
			mk("data", 4, descriptorpb.FieldDescriptorProto_TYPE_BYTES, "hi"),
			enumField,
		},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("pm.proto"), Package: proto.String("pm"), Syntax: proto.String("proto2"),
		Options:     &descriptorpb.FileOptions{JavaPackage: proto.String("test.x")},
		MessageType: []*descriptorpb.DescriptorProto{msg},
		EnumType:    []*descriptorpb.EnumDescriptorProto{kind},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	files, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	content := files["test/x/M.java"]
	t.Logf("M.java:\n%s", content)
	for _, want := range []string{`= "hi"`, "42L", "1.5f", "Kind.KIND_B"} {
		if !strings.Contains(content, want) {
			// Enum default may be rendered with imported relative name; accept Kind.KIND_B substring is the want.
			t.Fatalf("expected %q in M.java:\n%s", want, content)
		}
	}
	if !strings.Contains(content, "Base64") {
		t.Fatalf("bytes default must decode via Base64:\n%s", content)
	}
}

func TestJavaMapEntrySnakeCaseSkipped(t *testing.T) {
	entry := &descriptorpb.DescriptorProto{
		Name: proto.String("StatusByCodeEntry"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{
				Name: proto.String("key"), Number: proto.Int32(1),
				Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:  descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(),
			},
			{
				Name: proto.String("value"), Number: proto.Int32(2),
				Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:  descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			},
		},
		Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
	}
	mapField := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("status_by_code"), Number: proto.Int32(1),
		Label:    descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
		TypeName: proto.String(".pm.M.StatusByCodeEntry"),
	}
	msg := &descriptorpb.DescriptorProto{
		Name:       proto.String("M"),
		Field:      []*descriptorpb.FieldDescriptorProto{mapField},
		NestedType: []*descriptorpb.DescriptorProto{entry},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("pm.proto"), Package: proto.String("pm"), Syntax: proto.String("proto3"),
		Options:     &descriptorpb.FileOptions{JavaPackage: proto.String("test.x")},
		MessageType: []*descriptorpb.DescriptorProto{msg},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	gen := javagen.NewGenerator()
	files, err := gen.Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for name, content := range files {
		if strings.Contains(content, "class StatusByCodeEntry") {
			t.Fatalf("map entry class must be skipped in %s:\n%s", name, content)
		}
	}
}
