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

func msgField(name string, num int32, typeName string) *descriptorpb.FieldDescriptorProto {
	f := &descriptorpb.FieldDescriptorProto{
		Name: proto.String(name), Number: proto.Int32(num),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:  descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
	}
	if typeName != "" {
		f.TypeName = proto.String(typeName)
		f.Type = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
	}
	return f
}

func goFile(msgs ...*descriptorpb.DescriptorProto) protoreflect.FileDescriptor {
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: msgs,
	}, nil)
	if err != nil {
		panic(err)
	}
	return fd
}

func TestGoNestedAugmentFieldsMerged(t *testing.T) {
	host := &descriptorpb.DescriptorProto{
		Name:    proto.String("Host"),
		Options: msgOptsP(&webpb.OptMessageOpts{Open: proto.Bool(true), FieldReserve: proto.Int32(10)}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("id", 1, "")},
		NestedType: []*descriptorpb.DescriptorProto{{
			Name:    proto.String("Aug"),
			Options: msgOptsP(&webpb.OptMessageOpts{AugmentOf: proto.String("Host")}),
			Field:   []*descriptorpb.FieldDescriptorProto{msgField("extra", 1001, "")},
		}},
	}
	fd := goFile(host)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, "Extra string") {
		t.Fatalf("nested augment fields must merge into Host:\n%s", out.Content)
	}
}

func TestGoCrossFileExtendsWithoutImport(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:  proto.String("Base"),
		Field: []*descriptorpb.FieldDescriptorProto{msgField("base_field", 1, "")},
	}
	fdA, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("pa"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{base},
	}, nil)
	if err != nil {
		t.Fatalf("build A: %v", err)
	}
	child := &descriptorpb.DescriptorProto{
		Name:    proto.String("Child"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("Base")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("own", 1, "")},
	}
	fdB, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("b.proto"), Package: proto.String("pb"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{child},
	}, nil)
	if err != nil {
		t.Fatalf("build B: %v", err)
	}
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fdA, fdB}, fdB, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, "BaseField string") {
		t.Fatalf("cross-file extends without import must flatten parent fields:\n%s", out.Content)
	}
}

func TestGoFlattenedTypeNameCollisionRejected(t *testing.T) {
	outer := &descriptorpb.DescriptorProto{
		Name: proto.String("Outer"),
		EnumType: []*descriptorpb.EnumDescriptorProto{{
			Name: proto.String("Kind"),
			Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: proto.String("KIND_UNSPECIFIED"), Number: proto.Int32(0)},
			},
		}},
	}
	flat := &descriptorpb.DescriptorProto{
		Name:  proto.String("Outer_Kind"),
		Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	fd := goFile(outer, flat)
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
		t.Fatal("flattened Go type name collision must be rejected")
	}
}

func TestGoDuplicateAliasRejected(t *testing.T) {
	mk := func(name string, num int32, alias string) *descriptorpb.FieldDescriptorProto {
		f := msgField(name, num, "")
		o := &descriptorpb.FieldOptions{}
		proto.SetExtension(o, webpb.E_Opts, &webpb.FieldOpts{Go: &webpb.GoFieldOpts{Alias: proto.String(alias)}})
		f.Options = o
		return f
	}
	msg := &descriptorpb.DescriptorProto{
		Name:  proto.String("M"),
		Field: []*descriptorpb.FieldDescriptorProto{mk("first", 1, "x"), mk("second", 2, "x")},
	}
	fd := goFile(msg)
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
		t.Fatal("duplicate Go wire alias must be rejected")
	}
}

func TestGoMethodCollidingFieldNameRejected(t *testing.T) {
	msg := &descriptorpb.DescriptorProto{
		Name:  proto.String("M"),
		Field: []*descriptorpb.FieldDescriptorProto{msgField("webpb_path", 1, "")},
	}
	fd := goFile(msg)
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
		t.Fatal("field webpb_path collides with generated WebpbPath method and must be rejected")
	}
}

func TestGoContextNormalized(t *testing.T) {
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsP(&webpb.OptMessageOpts{Context: proto.String("api/")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	fd := goFile(msg)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, `MContext = "/api"`) {
		t.Fatalf("Go context must be normalized like Java/TS:\n%s", out.Content)
	}
}

func TestGoDerivedNameCollisionRejected(t *testing.T) {
	mk := func(name string) *descriptorpb.DescriptorProto {
		return &descriptorpb.DescriptorProto{
			Name:  proto.String(name),
			Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
		}
	}
	for _, names := range [][2]string{{"Foo", "NewFoo"}, {"Foo", "FooClass"}} {
		fd := goFile(mk(names[0]), mk(names[1]))
		if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
			t.Fatalf("generated name collision between %q and %q must be rejected", names[0], names[1])
		}
	}
}
