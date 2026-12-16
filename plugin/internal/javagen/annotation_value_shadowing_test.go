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

func TestJavaAnnotationValueShadowedByNested(t *testing.T) {
	fo := &descriptorpb.FileOptions{JavaPackage: proto.String("com.example.p")}
	proto.SetExtension(fo, webpb.E_FOpts, &webpb.FileOpts{Java: &webpb.JavaFileOpts{Import: []string{"jakarta.validation.constraints.NotNull"}}})
	f := jStr8("a", 1)
	fop := &descriptorpb.FieldOptions{}
	proto.SetExtension(fop, webpb.E_Opts, &webpb.FieldOpts{Java: &webpb.JavaFieldOpts{Annotation: []string{"@NotNull(groups = Kind.class)"}}})
	f.Options = fop
	nestedKind := jEnum("Kind", "NESTED_A")
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), Field: []*descriptorpb.FieldDescriptorProto{f}, EnumType: []*descriptorpb.EnumDescriptorProto{nestedKind}}
	topKind := jEnum("Kind", "TOP_A")
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"),
		Options: fo, MessageType: []*descriptorpb.DescriptorProto{outer}, EnumType: []*descriptorpb.EnumDescriptorProto{topKind},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	joined := out["com/example/p/Outer.java"]
	t.Logf("outer.java:\n%s", joined)
	if strings.Contains(joined, "groups = Kind.class") {
		t.Fatalf("annotation value Kind shadowed by nested Kind must be qualified:\n%s", joined)
	}
}
