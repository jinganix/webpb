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

func TestJavaNestedAnnotationNameCollision(t *testing.T) {
	fo := &descriptorpb.FileOptions{JavaPackage: proto.String("com.example.p")}
	proto.SetExtension(fo, webpb.E_FOpts, &webpb.FileOpts{Java: &webpb.JavaFileOpts{Import: []string{"jakarta.validation.constraints.NotNull"}}})
	f := jStr8("a", 1)
	fop := &descriptorpb.FieldOptions{}
	proto.SetExtension(fop, webpb.E_Opts, &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Valid: &webpb.FieldValidation{Required: proto.Bool(true)}}})
	f.Options = fop
	nested := &descriptorpb.DescriptorProto{Name: proto.String("NotNull"), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), Field: []*descriptorpb.FieldDescriptorProto{f}, NestedType: []*descriptorpb.DescriptorProto{nested}}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"),
		Options: fo, MessageType: []*descriptorpb.DescriptorProto{outer},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	joined := ""
	for _, v := range out {
		joined += v
	}
	if !strings.Contains(joined, "@jakarta.validation.constraints.NotNull") {
		t.Fatalf("annotation shadowed by nested NotNull must be fully qualified:\n%s", joined)
	}
}

func TestJavaNestedTypeShadowsTopLevelFieldType(t *testing.T) {
	kindField := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("kind"), Number: proto.Int32(1),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:  descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(), TypeName: proto.String(".p.Kind"),
	}
	nestedKind := jEnum("Kind", "NESTED_A")
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), Field: []*descriptorpb.FieldDescriptorProto{kindField}, EnumType: []*descriptorpb.EnumDescriptorProto{nestedKind}}
	topKind := jEnum("Kind", "TOP_A", "TOP_B")
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{outer}, []*descriptorpb.EnumDescriptorProto{topKind})
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	joined := out["com/example/p/Outer.java"]
	if !strings.Contains(joined, "private com.example.p.Kind kind;") {
		t.Fatalf("field type shadowed by nested Kind must be fully qualified:\n%s", joined)
	}
	// Reference to the nested enum itself stays Outer.Kind.
	if !strings.Contains(joined, "Outer.Kind") && !strings.Contains(joined, "private Outer.Kind") {
		t.Logf("nested self-reference form:\n%s", joined)
	}
}
