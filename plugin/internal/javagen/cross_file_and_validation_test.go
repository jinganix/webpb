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

func jField(name string, num int32, typ descriptorpb.FieldDescriptorProto_Type, typeName string, fo *webpb.FieldOpts) *descriptorpb.FieldDescriptorProto {
	f := &descriptorpb.FieldDescriptorProto{
		Name: proto.String(name), Number: proto.Int32(num),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:  typ.Enum(),
	}
	if typeName != "" {
		f.TypeName = proto.String(typeName)
	}
	if fo != nil {
		o := &descriptorpb.FieldOptions{}
		proto.SetExtension(o, webpb.E_Opts, fo)
		f.Options = o
	}
	return f
}

func jMsgOpts(opt *webpb.OptMessageOpts) *descriptorpb.MessageOptions {
	mo := &descriptorpb.MessageOptions{}
	proto.SetExtension(mo, webpb.E_MOpts, &webpb.MessageOpts{Opt: opt})
	return mo
}

func jFile(name, pkg, javaPkg string, msgs ...*descriptorpb.DescriptorProto) protoreflect.FileDescriptor {
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String(name), Package: proto.String(pkg), Syntax: proto.String("proto2"),
		Options:     &descriptorpb.FileOptions{JavaPackage: proto.String(javaPkg)},
		MessageType: msgs,
	}, nil)
	if err != nil {
		panic(err)
	}
	return fd
}

func TestJavaNestedAugmentFieldsMerged(t *testing.T) {
	host := &descriptorpb.DescriptorProto{
		Name:    proto.String("Host"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Open: proto.Bool(true), FieldReserve: proto.Int32(10)}),
		Field: []*descriptorpb.FieldDescriptorProto{
			jField("id", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil),
		},
		NestedType: []*descriptorpb.DescriptorProto{{
			Name:    proto.String("Aug"),
			Options: jMsgOpts(&webpb.OptMessageOpts{AugmentOf: proto.String("Host")}),
			Field: []*descriptorpb.FieldDescriptorProto{
				jField("extra", 1001, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil),
			},
		}},
	}
	fd := jFile("a.proto", "p", "com.example.p", host)
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	content := out["com/example/p/Host.java"]
	if !strings.Contains(content, "getExtra()") {
		t.Fatalf("nested augment fields must merge into Host:\n%s", content)
	}
	if strings.Contains(content, "class Aug") {
		t.Fatalf("nested augment message must not be generated as a class:\n%s", content)
	}
}

func TestJavaCrossFileExtendsWithoutImport(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:  proto.String("Base"),
		Field: []*descriptorpb.FieldDescriptorProto{jField("base_field", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil)},
	}
	fdA := jFile("a.proto", "pa", "com.example.pa", base)
	child := &descriptorpb.DescriptorProto{
		Name:    proto.String("Child"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Extends: proto.String("Base")}),
		Field:   []*descriptorpb.FieldDescriptorProto{jField("own", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil)},
	}
	fdB := jFile("b.proto", "pb", "com.example.pb", child)
	out, err := javagen.NewGenerator().Generate(fdB, []protoreflect.FileDescriptor{fdA, fdB})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	content := out["com/example/pb/Child.java"]
	if !strings.Contains(content, "extends Base") {
		t.Fatalf("cross-file extends without import must resolve:\n%s", content)
	}
}

func TestJavaValidationRejectsBadFlagsAndBounds(t *testing.T) {
	gen := func(valid *webpb.FieldValidation, typ descriptorpb.FieldDescriptorProto_Type) error {
		fileOpts := &descriptorpb.FileOptions{JavaPackage: proto.String("com.example.p")}
		proto.SetExtension(fileOpts, webpb.E_FOpts, &webpb.FileOpts{Java: &webpb.JavaFileOpts{Import: []string{
			"jakarta.validation.constraints.Pattern", "jakarta.validation.constraints.Min", "java.util.regex.Pattern",
		}}})
		f := jField("a", 1, typ, "", &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Valid: valid}})
		msg := &descriptorpb.DescriptorProto{
			Name:  proto.String("M"),
			Field: []*descriptorpb.FieldDescriptorProto{f},
		}
		fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
			Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"),
			Options:     fileOpts,
			MessageType: []*descriptorpb.DescriptorProto{msg},
		}, nil)
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		_, err = javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
		return err
	}
	if err := gen(&webpb.FieldValidation{Pattern: proto.String("^x$"), PatternFlags: proto.String("q")}, descriptorpb.FieldDescriptorProto_TYPE_STRING); err == nil {
		t.Fatal("unknown pattern flag q must be rejected (would emit Pattern.Flag.Q)")
	}
	if err := gen(&webpb.FieldValidation{Min: proto.String("1.5")}, descriptorpb.FieldDescriptorProto_TYPE_INT32); err == nil {
		t.Fatal("fractional bound on an integral field must be rejected (would emit @Min(1.5))")
	}
	if err := gen(&webpb.FieldValidation{Min: proto.String("abc")}, descriptorpb.FieldDescriptorProto_TYPE_STRING); err == nil {
		t.Fatal("non-numeric bound must be rejected (would emit @Min(abc))")
	}
}

func TestJavaAccessorCollisionRejected(t *testing.T) {
	msg := &descriptorpb.DescriptorProto{
		Name: proto.String("M"),
		Field: []*descriptorpb.FieldDescriptorProto{
			jField("x", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil),
			jField("X", 2, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil),
		},
	}
	fd := jFile("a.proto", "p", "com.example.p", msg)
	if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err == nil {
		t.Fatal("fields x and X both emit getX/setX and must be rejected")
	}
}

func TestJavaKeywordFieldNamesRejected(t *testing.T) {
	for _, name := range []string{"class", "int"} {
		msg := &descriptorpb.DescriptorProto{
			Name: proto.String("M"),
			Field: []*descriptorpb.FieldDescriptorProto{
				jField(name, 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil),
			},
		}
		fd := jFile("a.proto", "p", "com.example.p", msg)
		if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err == nil {
			t.Fatalf("Java keyword field name %q must be rejected instead of emitting uncompilable Java", name)
		}
	}
}

// A java_package merely starting with com.google.protobuf (here
// com.google.protobufish) is a user package: it must generate output.
func TestJavaProtobufishPackageNotIgnored(t *testing.T) {
	m := &descriptorpb.DescriptorProto{Name: proto.String("Thing"), Field: []*descriptorpb.FieldDescriptorProto{
		jField("name", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil),
	}}
	fd := jFile("c.proto", "protish", "com.google.protobufish", m)
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	found := false
	for _, content := range out {
		if strings.Contains(content, "class Thing") {
			found = true
		}
	}
	if !found {
		t.Fatalf("com.google.protobufish must generate: %v", out)
	}
}
