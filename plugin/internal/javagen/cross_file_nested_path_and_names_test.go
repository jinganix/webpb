package javagen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/javagen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func jStr8(name string, num int32) *descriptorpb.FieldDescriptorProto {
	return jField(name, num, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil)
}

func TestJavaCrossFileNestedAugmentTarget(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}}
	user := &descriptorpb.DescriptorProto{
		Name:    proto.String("User"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Open: proto.Bool(true), FieldReserve: proto.Int32(10)}),
		Field:   []*descriptorpb.FieldDescriptorProto{jStr8("id", 1)},
	}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{user, inner}}
	fdO := jFileWithDeps(t, "o.proto", "po", "com.o", []*descriptorpb.DescriptorProto{outer}, nil)
	aug := &descriptorpb.DescriptorProto{
		Name:    proto.String("Aug"),
		Options: jMsgOpts(&webpb.OptMessageOpts{AugmentOf: proto.String("po.Outer.User")}),
		Field:   []*descriptorpb.FieldDescriptorProto{jField("inn", 1001, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".po.Outer.Inner", nil)},
	}
	fdA := jFileWithDeps(t, "aug.proto", "pc", "com.pc", []*descriptorpb.DescriptorProto{aug}, nil, fdO)
	out, err := javagen.NewGenerator().Generate(fdO, []protoreflect.FileDescriptor{fdO, fdA})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	content := out["com/o/Outer.java"]
	if !strings.Contains(content, "private Outer.Inner inn;") {
		t.Fatalf("augment field typed by nested Inner must merge into User:\n%s", content)
	}
}

func TestJavaCrossFileNestedBaseSubtype(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: jMsgOpts(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field:   []*descriptorpb.FieldDescriptorProto{jStr8("type", 1)},
	}
	outerB := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{base}}
	fdB := jFileWithDeps(t, "b.proto", "po", "com.o", []*descriptorpb.DescriptorProto{outerB}, nil)
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Extends: proto.String("po.Outer.Base"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)},
	}
	fdS := jFileWithDeps(t, "s.proto", "pc", "com.pc", []*descriptorpb.DescriptorProto{sub}, nil, fdB)
	out, err := javagen.NewGenerator().Generate(fdS, []protoreflect.FileDescriptor{fdB, fdS})
	if err != nil {
		t.Fatalf("gen sub: %v", err)
	}
	content := out["com/pc/Sub.java"]
	if !strings.Contains(content, "extends Outer.Base") || !strings.Contains(content, "import com.o.Outer;") {
		t.Fatalf("subtype of nested cross-file base must extend Outer.Base:\n%s", content)
	}
}

func TestJavaDeepNestedEnumCrossFile(t *testing.T) {
	kind := jEnum("Kind", "A", "B")
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"), EnumType: []*descriptorpb.EnumDescriptorProto{kind}}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{inner}}
	fdO := jFileWithDeps(t, "o.proto", "po", "com.o", []*descriptorpb.DescriptorProto{outer}, nil)
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{
		jField("k", 1, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".po.Outer.Inner.Kind", nil),
	}}
	fdM := jFileWithDeps(t, "m.proto", "pc", "com.m", []*descriptorpb.DescriptorProto{m}, nil, fdO)
	out, err := javagen.NewGenerator().Generate(fdM, []protoreflect.FileDescriptor{fdO, fdM})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	content := out["com/m/M.java"]
	if !strings.Contains(content, "private Outer.Inner.Kind k;") {
		t.Fatalf("deep nested enum field must use Outer.Inner.Kind:\n%s", content)
	}
}

func TestJavaMapFinalPlaceholderAccepted(t *testing.T) {
	entry := &descriptorpb.DescriptorProto{Name: proto.String("AttrsEntry"), Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
		Field: []*descriptorpb.FieldDescriptorProto{jStr8("key", 1), jStr8("value", 2)}}
	attrs := jField("attrs", 1, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".p.M.AttrsEntry", nil)
	attrs.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	build := func(path string) protoreflect.FileDescriptor {
		m := &descriptorpb.DescriptorProto{
			Name:       proto.String("M"),
			Options:    jMsgOpts(&webpb.OptMessageOpts{Path: proto.String(path)}),
			Field:      []*descriptorpb.FieldDescriptorProto{attrs},
			NestedType: []*descriptorpb.DescriptorProto{entry},
		}
		return jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
	}
	fd := build("/x?attrs={attrs}")
	if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err != nil {
		t.Fatalf("query map final placeholder must stay valid: %v", err)
	}
	pathFd := build("/x/{attrs}")
	if _, err := javagen.NewGenerator().Generate(pathFd, []protoreflect.FileDescriptor{pathFd}); err == nil {
		t.Fatal("path map final placeholder must be rejected")
	}
}

func TestJavaMessageAndBytesFinalPlaceholderRejected(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}}
	cases := map[string]*descriptorpb.FieldDescriptorProto{
		"message": jField("f", 1, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".p.Inner", nil),
		"bytes":   jField("f", 1, descriptorpb.FieldDescriptorProto_TYPE_BYTES, "", nil),
	}
	for name, f := range cases {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: jMsgOpts(&webpb.OptMessageOpts{Path: proto.String("/x/{f}")}),
			Field:   []*descriptorpb.FieldDescriptorProto{f},
		}
		fd := jFileWithEnums([]*descriptorpb.DescriptorProto{inner, m}, nil)
		if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err == nil {
			t.Fatalf("%s final placeholder must be rejected (Java runtime throws / base64-diverges)", name)
		}
	}
}

func TestJavaLowercaseMethodUppercased(t *testing.T) {
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Method: proto.String("get")}),
		Field:   []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)},
	}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	content := out["com/example/p/M.java"]
	if !strings.Contains(content, `WEBPB_METHOD = "GET"`) {
		t.Fatalf("lowercase method must be emitted uppercase (processor splices RequestMethod.<METHOD>):\n%s", content)
	}
}

func TestJavaReservedTypeNamesRejected(t *testing.T) {
	// A generated type named String/List/Map/... in the same package
	// shadows the JDK types every generated file references, breaking
	// compilation of the whole package.
	for _, name := range []string{"String", "List", "Map", "Set", "Collection", "Integer", "Long", "Double", "Float", "Boolean", "Enumeration", "WebpbSubValue"} {
		m := &descriptorpb.DescriptorProto{Name: proto.String(name), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}}
		fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
		if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err == nil {
			t.Fatalf("Java type %s must be rejected (collides with generated JDK/runtime imports)", name)
		}
	}
	// Enum with a reserved name, and a nested message with a reserved name.
	fdE := jFileWithEnums(nil, []*descriptorpb.EnumDescriptorProto{jEnum("String", "A")})
	if _, err := javagen.NewGenerator().Generate(fdE, []protoreflect.FileDescriptor{fdE}); err == nil {
		t.Fatal("Java enum String must be rejected")
	}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{
		{Name: proto.String("List"), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}},
	}}
	fdN := jFileWithEnums([]*descriptorpb.DescriptorProto{outer}, nil)
	if _, err := javagen.NewGenerator().Generate(fdN, []protoreflect.FileDescriptor{fdN}); err == nil {
		t.Fatal("nested Java type Outer.List must be rejected")
	}
}

func TestJavaExtendsWellKnownRejected(t *testing.T) {
	wm := &descriptorpb.DescriptorProto{Name: proto.String("Timestamp"), Field: []*descriptorpb.FieldDescriptorProto{jStr8("seconds", 1)}}
	fdW := jFileWithDeps(t, "google/protobuf/timestamp.proto", "google.protobuf", "com.google.protobuf", []*descriptorpb.DescriptorProto{wm}, nil)
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Extends: proto.String("google.protobuf.Timestamp")}),
		Field:   []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)},
	}
	fdM := jFileWithDeps(t, "m.proto", "pm", "com.m", []*descriptorpb.DescriptorProto{m}, nil, fdW)
	if _, err := javagen.NewGenerator().Generate(fdM, []protoreflect.FileDescriptor{fdW, fdM}); err == nil {
		t.Fatal("extends of a well-known type must be rejected (protobuf-java WKT classes are final)")
	}
}

func TestJavaPackageValidation(t *testing.T) {
	// java_package segments are spliced into `package ...;` verbatim;
	// keywords or non-identifiers would emit uncompilable Java.
	for _, pkg := range []string{"com.class", "com.2bad", "com..x", "com.my-pkg"} {
		m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}}
		fd := jFileWithDeps(t, "m.proto", "pm", pkg, []*descriptorpb.DescriptorProto{m}, nil)
		if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err == nil {
			t.Fatalf("java_package %q must be rejected", pkg)
		}
	}
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}}
	fd := jFileWithDeps(t, "m.proto", "pm", "com.ok_name", []*descriptorpb.DescriptorProto{m}, nil)
	if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err != nil {
		t.Fatalf("valid java_package com.ok_name rejected: %v", err)
	}
}
