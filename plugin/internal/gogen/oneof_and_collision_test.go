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

func fieldOpts(f *descriptorpb.FieldDescriptorProto, fo *webpb.FieldOpts) *descriptorpb.FieldDescriptorProto {
	o := &descriptorpb.FieldOptions{}
	proto.SetExtension(o, webpb.E_Opts, fo)
	f.Options = o
	return f
}

func enum(name string, values ...string) *descriptorpb.EnumDescriptorProto {
	e := &descriptorpb.EnumDescriptorProto{Name: proto.String(name)}
	for i, v := range values {
		e.Value = append(e.Value, &descriptorpb.EnumValueDescriptorProto{
			Name: proto.String(v), Number: proto.Int32(int32(i)),
		})
	}
	return e
}

func TestGoOneofCaseMethodCollidesWithField(t *testing.T) {
	a := msgField("a", 1, "")
	a.OneofIndex = proto.Int32(0)
	msg := &descriptorpb.DescriptorProto{
		Name:      proto.String("M"),
		OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("choice")}},
		Field:     []*descriptorpb.FieldDescriptorProto{a, msgField("choice_case", 2, "")},
	}
	fd := goFile(msg)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err == nil && strings.Contains(out.Content, "ChoiceCaseCase") && strings.Contains(out.Content, "ChoiceCase string") {
		t.Fatalf("oneof Case method ChoiceCase collides with field ChoiceCase:\n%s", out.Content)
	}
	if err == nil && strings.Contains(out.Content, "func (m *M) ChoiceCase()") && strings.Contains(out.Content, "ChoiceCase string") {
		t.Fatalf("oneof Case method ChoiceCase collides with field ChoiceCase:\n%s", out.Content)
	}
}

func TestGoOneofCaseSkipsGenericOmittedField(t *testing.T) {
	a := fieldOpts(msgField("a", 1, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Omitted: proto.Bool(true)}})
	a.OneofIndex = proto.Int32(0)
	b := msgField("b", 2, "")
	b.OneofIndex = proto.Int32(0)
	msg := &descriptorpb.DescriptorProto{
		Name:      proto.String("M"),
		OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("choice")}},
		Field:     []*descriptorpb.FieldDescriptorProto{a, b},
	}
	fd := goFile(msg)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		return // rejected: acceptable
	}
	if strings.Contains(out.Content, "m.A !=") {
		t.Fatalf("oneof Case references generically-omitted field A:\n%s", out.Content)
	}
}

func TestGoPathReferencingGoOmittedFieldRejected(t *testing.T) {
	secret := fieldOpts(msgField("secret", 1, ""), &webpb.FieldOpts{Go: &webpb.GoFieldOpts{Omitted: proto.Bool(true)}})
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsP(&webpb.OptMessageOpts{Path: proto.String("/x/{secret}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{secret},
	}
	fd := goFile(msg)
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
		t.Fatal("path referencing go-omitted field must be rejected")
	}
}

func TestGoEnumValueConstCollisionsRejected(t *testing.T) {
	cases := []struct {
		name string
		msgs []*descriptorpb.DescriptorProto
	}{
		{"across enums", []*descriptorpb.DescriptorProto{
			{Name: proto.String("Holder")},
		}},
	}
	_ = cases
	// enum Foo.BAR_BAZ vs enum Foo_BAR.BAZ -> both const Foo_BAR_BAZ
	fd1, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		EnumType: []*descriptorpb.EnumDescriptorProto{enum("Foo", "BAR_BAZ"), enum("Foo_BAR", "BAZ")},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd1}, fd1, gogen.Options{}); err == nil {
		t.Fatal("enum value const collision Foo_BAR_BAZ across enums must be rejected")
	}
	// enum Foo.BAR -> const Foo_BAR vs message Foo_BAR type
	fd2, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		EnumType:    []*descriptorpb.EnumDescriptorProto{enum("Foo", "BAR")},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Foo_BAR"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}},
	}, nil)
	if err != nil {
		t.Fatalf("build2: %v", err)
	}
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd2}, fd2, gogen.Options{}); err == nil {
		t.Fatal("enum value const Foo_BAR colliding with message type must be rejected")
	}
	// alias consts across packages sharing one Go package: pa.Foo.BAR alias
	// ConstFoo_BAR vs pb.ConstFoo.BAR primary ConstFoo_BAR
	fd3, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("pa"), Syntax: proto.String("proto3"),
		EnumType: []*descriptorpb.EnumDescriptorProto{enum("Foo", "BAR")},
	}, nil)
	if err != nil {
		t.Fatalf("build3: %v", err)
	}
	fd4, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("b.proto"), Package: proto.String("pb"), Syntax: proto.String("proto3"),
		EnumType: []*descriptorpb.EnumDescriptorProto{enum("ConstFoo", "BAR")},
	}, nil)
	if err != nil {
		t.Fatalf("build4: %v", err)
	}
	if err := gogen.NewGenerator().CheckPackageCollisions([]protoreflect.FileDescriptor{fd3, fd4}, gogen.Options{EnumAutoAlias: true}); err == nil {
		t.Fatal("enum alias const collision ConstFoo_BAR must be rejected")
	}
}

func TestGoCrossFileSamePackageCollisionsRejected(t *testing.T) {
	outer := &descriptorpb.DescriptorProto{
		Name: proto.String("Outer"),
		EnumType: []*descriptorpb.EnumDescriptorProto{{
			Name:  proto.String("Kind"),
			Value: []*descriptorpb.EnumValueDescriptorProto{{Name: proto.String("K"), Number: proto.Int32(0)}},
		}},
	}
	fdA, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("pa"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{outer},
	}, nil)
	if err != nil {
		t.Fatalf("build A: %v", err)
	}
	flat := &descriptorpb.DescriptorProto{Name: proto.String("Outer_Kind"),
		Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
	fdB, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("b.proto"), Package: proto.String("pb"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{flat},
	}, nil)
	if err != nil {
		t.Fatalf("build B: %v", err)
	}
	opts := gogen.Options{Package: "shared"}
	if err := gogen.NewGenerator().CheckPackageCollisions([]protoreflect.FileDescriptor{fdA, fdB}, opts); err == nil {
		t.Fatal("cross-file flattened collision Outer_Kind in same Go package must be rejected")
	}
	foo := &descriptorpb.DescriptorProto{Name: proto.String("Foo"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
	newFoo := &descriptorpb.DescriptorProto{Name: proto.String("NewFoo"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
	fdC, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("c.proto"), Package: proto.String("pc"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{foo},
	}, nil)
	if err != nil {
		t.Fatalf("build C: %v", err)
	}
	fdD, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("d.proto"), Package: proto.String("pd"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{newFoo},
	}, nil)
	if err != nil {
		t.Fatalf("build D: %v", err)
	}
	if err := gogen.NewGenerator().CheckPackageCollisions([]protoreflect.FileDescriptor{fdC, fdD}, opts); err == nil {
		t.Fatal("cross-file derived collision NewFoo in same Go package must be rejected")
	}
	// Different resolved packages do not collide.
	if err := gogen.NewGenerator().CheckPackageCollisions([]protoreflect.FileDescriptor{fdA, fdB}, gogen.Options{}); err == nil {
		// default package is also shared (webpbpb), so this must error too
		t.Fatal("cross-file flattened collision in default shared package must be rejected")
	}
}

func TestGoSubtypePropUsesExplicitGoAlias(t *testing.T) {
	kindF := fieldOpts(msgField("kind", 1, ""), &webpb.FieldOpts{Go: &webpb.GoFieldOpts{Alias: proto.String("k")}})
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsP(&webpb.OptMessageOpts{SubType: proto.String("kind")}),
		Field:   []*descriptorpb.FieldDescriptorProto{kindF},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	fd := goFile(base, sub)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Contains(out.Content, `data["kind"]`) && !strings.Contains(out.Content, `data["k"]`) {
		t.Fatalf("subtype dispatch must read wire alias k, not proto name kind:\n%s", out.Content)
	}
}

func TestGoSubtypePropUsesFieldAutoAlias(t *testing.T) {
	kindF := fieldOpts(msgField("kind", 1, ""), &webpb.FieldOpts{Go: &webpb.GoFieldOpts{AutoAlias: proto.Bool(true)}})
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsP(&webpb.OptMessageOpts{SubType: proto.String("kind")}),
		Field:   []*descriptorpb.FieldDescriptorProto{kindF},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	fd := goFile(base, sub)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	// kind=1 with auto alias -> "a"
	if !strings.Contains(out.Content, `data["a"]`) {
		t.Fatalf("subtype dispatch must read auto alias a for field-level auto_alias:\n%s", out.Content)
	}
}
