package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Record<boolean, V> fails strict tsc (boolean is not a valid Record
// key type); JS object keys are strings, so a bool-keyed map must
// render Record<string, V>.
func TestTsBoolMapKeyRendersStringRecord(t *testing.T) {
	entry := &descriptorpb.DescriptorProto{
		Name: proto.String("FlagsEntry"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{Name: proto.String("key"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_BOOL.Enum()},
			{Name: proto.String("value"), Number: proto.Int32(2), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
		},
		Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
	}
	mapField := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("flags"), Number: proto.Int32(1),
		Label:    descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
		TypeName: proto.String(".pm.M.FlagsEntry"),
	}
	msg := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{mapField}, NestedType: []*descriptorpb.DescriptorProto{entry}}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("pm.proto"), Package: proto.String("pm"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{msg},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Contains(out, "Record<boolean") {
		t.Fatalf("bool map key must not render Record<boolean (strict tsc rejects it):\n%s", out)
	}
	if !strings.Contains(out, "Record<string, string>") {
		t.Fatalf("bool map key must render Record<string, string>:\n%s", out)
	}
}

// A hand-written base class supplied through a raw (f_opts).ts.import
// has no generated I<Name> interface, so the generated interface must
// not extend the phantom ICustom; the class still extends Custom.
func TestTsExternalImportExtendsHasNoPhantomInterface(t *testing.T) {
	fileOpts := &descriptorpb.FileOptions{}
	proto.SetExtension(fileOpts, webpb.E_FOpts, &webpb.FileOpts{Ts: &webpb.TsFileOpts{
		Import: []string{"import { Custom } from 'external/custom'"},
	}})
	child := &descriptorpb.DescriptorProto{
		Name:    proto.String("ExtChild"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Custom")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("extra", 1, "")},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		Options:     fileOpts,
		MessageType: []*descriptorpb.DescriptorProto{child},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Contains(out, "ICustom") {
		t.Fatalf("external base must not invent an ICustom interface reference:\n%s", out)
	}
	if !strings.Contains(out, "class ExtChild extends Custom") {
		t.Fatalf("class must still extend the imported Custom:\n%s", out)
	}
	if !strings.Contains(out, "export interface IExtChild {") {
		t.Fatalf("interface must stand alone without an extends clause:\n%s", out)
	}
}
