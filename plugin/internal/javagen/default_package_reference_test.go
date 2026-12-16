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

// A generated class in a named Java package cannot reference a type
// from the default (unnamed) package: javac rejects it and the user
// cannot supply the type by hand because webpb generates it. Naming
// the package must therefore be rejected at generation time instead
// of emitting uncompilable Java.
func TestJavaNamedPackageReferencingDefaultPackageTypeRejected(t *testing.T) {
	dep := &descriptorpb.DescriptorProto{Name: proto.String("NoPackage"), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}}
	fdDep := jFileWithDeps(t, "dep.proto", "dep", "", []*descriptorpb.DescriptorProto{dep}, nil)

	fieldMsg := &descriptorpb.DescriptorProto{Name: proto.String("Holder"), Field: []*descriptorpb.FieldDescriptorProto{
		jField("dep", 1, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".dep.NoPackage", nil),
	}}
	fdHolder := jFileWithDeps(t, "m.proto", "pm", "com.example", []*descriptorpb.DescriptorProto{fieldMsg}, nil, fdDep)
	if _, err := javagen.NewGenerator().Generate(fdHolder, []protoreflect.FileDescriptor{fdDep, fdHolder}); err == nil {
		t.Fatal("named-package field referencing a default-package type must be rejected")
	} else if !strings.Contains(err.Error(), "java_package") {
		t.Fatalf("error must point at the missing java_package, got: %v", err)
	}

	extendsMsg := &descriptorpb.DescriptorProto{
		Name:    proto.String("Child"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Extends: proto.String("dep.NoPackage")}),
		Field:   []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)},
	}
	fdChild := jFileWithDeps(t, "c.proto", "pc", "com.example", []*descriptorpb.DescriptorProto{extendsMsg}, nil, fdDep)
	if _, err := javagen.NewGenerator().Generate(fdChild, []protoreflect.FileDescriptor{fdDep, fdChild}); err == nil {
		t.Fatal("named-package extends of a default-package type must be rejected")
	}

	// A map value typed by a default-package type is caught too: the
	// map entry itself is declared in the named file, so checking only
	// the entry type would miss the value type.
	mapEntry := func(entryName, valueTypeName string, valueType descriptorpb.FieldDescriptorProto_Type) *descriptorpb.DescriptorProto {
		return &descriptorpb.DescriptorProto{
			Name: proto.String(entryName),
			Field: []*descriptorpb.FieldDescriptorProto{
				jField("key", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil),
				jField("value", 2, valueType, valueTypeName, nil),
			},
			Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
		}
	}
	mapField := jField("by_kind", 1, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".pm.MapHolder.ByKindEntry", nil)
	mapField.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	mapMsg := &descriptorpb.DescriptorProto{
		Name:       proto.String("MapHolder"),
		Field:      []*descriptorpb.FieldDescriptorProto{mapField},
		NestedType: []*descriptorpb.DescriptorProto{mapEntry("ByKindEntry", ".dep.Kind", descriptorpb.FieldDescriptorProto_TYPE_ENUM)},
	}
	depEnum := &descriptorpb.EnumDescriptorProto{
		Name: proto.String("Kind"),
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("KIND_UNSPECIFIED"), Number: proto.Int32(0)},
		},
	}
	fdDepEnum := jFileWithDeps(t, "kind.proto", "dep", "", nil, []*descriptorpb.EnumDescriptorProto{depEnum})
	fdMap := jFileWithDeps(t, "mm.proto", "pm", "com.example", []*descriptorpb.DescriptorProto{mapMsg}, nil, fdDepEnum)
	if _, err := javagen.NewGenerator().Generate(fdMap, []protoreflect.FileDescriptor{fdDepEnum, fdMap}); err == nil {
		t.Fatal("named-package map value referencing a default-package enum must be rejected")
	}

	// Both files in the default package can still reference each other.
	fdPlain := jFileWithDeps(t, "p.proto", "pp", "", []*descriptorpb.DescriptorProto{fieldMsg}, nil, fdDep)
	if _, err := javagen.NewGenerator().Generate(fdPlain, []protoreflect.FileDescriptor{fdDep, fdPlain}); err != nil {
		t.Fatalf("default-package to default-package reference must stay allowed: %v", err)
	}

	// A named declaring package stays allowed.
	fdDepNamed := jFileWithDeps(t, "dep.proto", "dep", "com.dep", []*descriptorpb.DescriptorProto{dep}, nil)
	fdHolderNamed := jFileWithDeps(t, "m.proto", "pm", "com.example", []*descriptorpb.DescriptorProto{fieldMsg}, nil, fdDepNamed)
	if _, err := javagen.NewGenerator().Generate(fdHolderNamed, []protoreflect.FileDescriptor{fdDepNamed, fdHolderNamed}); err != nil {
		t.Fatalf("named-to-named reference must stay allowed: %v", err)
	}
}
