package core_test

import (
	"testing"

	"github.com/jinganix/webpb/plugin/internal/commons"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// mapFinalFile builds a ListRequest with a pageable.sort map field whose
// value is either an enum (the sort convention) or another type.
func mapFinalFile(t *testing.T, valueType descriptorpb.FieldDescriptorProto_Type, typeName string) protoreflect.FileDescriptor {
	t.Helper()
	entry := &descriptorpb.DescriptorProto{
		Name:    proto.String("SortEntry"),
		Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
		Field: []*descriptorpb.FieldDescriptorProto{
			{
				Name: proto.String("key"), Number: proto.Int32(1),
				Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:  descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			},
			{
				Name: proto.String("value"), Number: proto.Int32(2),
				Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:  valueType.Enum(), TypeName: proto.String(typeName),
			},
		},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("pageable.proto"), Package: proto.String("p"),
		Syntax: proto.String("proto3"),
		EnumType: []*descriptorpb.EnumDescriptorProto{{
			Name: proto.String("Direction"),
			Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: proto.String("ASC"), Number: proto.Int32(0)},
				{Name: proto.String("DESC"), Number: proto.Int32(1)},
			},
		}},
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name: proto.String("Pageable"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{
						Name: proto.String("page"), Number: proto.Int32(1),
						Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
						Type:  descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(),
					},
					{
						Name: proto.String("sort"), Number: proto.Int32(2),
						Label:    descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
						Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
						TypeName: proto.String(".p.Pageable.SortEntry"),
					},
				},
				NestedType: []*descriptorpb.DescriptorProto{entry},
			},
			{
				Name: proto.String("ListRequest"),
				Field: []*descriptorpb.FieldDescriptorProto{{
					Name: proto.String("pageable"), Number: proto.Int32(1),
					Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
					Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
					TypeName: proto.String(".p.Pageable"),
				}},
			},
		},
	}, nil)
	if err != nil {
		t.Fatalf("build descriptor: %v", err)
	}
	return fd
}

func validateMapFinal(t *testing.T, fd protoreflect.FileDescriptor) error {
	t.Helper()
	group, err := commons.Of("/x?page={pageable.page}&sort={pageable.sort}")
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	return core.Validation(group, fd.Messages().ByName("ListRequest"), []protoreflect.FileDescriptor{fd})
}

// sort={pageable.sort} is the standard pageable sort query: TS query()
// expands a map<string, enum> into repeated `sort=field,direction`
// parameters. Codegen must keep accepting it.
func TestValidationAcceptsEnumMapFinalAccessor(t *testing.T) {
	fd := mapFinalFile(t, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".p.Direction")
	if err := validateMapFinal(t, fd); err != nil {
		t.Fatalf("enum map final accessor must stay valid: %v", err)
	}
}

// Other map values still have no agreed rendering across runtimes, so
// the codegen guard must keep rejecting them.
func TestValidationRejectsStringMapFinalAccessor(t *testing.T) {
	fd := mapFinalFile(t, descriptorpb.FieldDescriptorProto_TYPE_STRING, "")
	if err := validateMapFinal(t, fd); err == nil {
		t.Fatal("string map final accessor must be rejected")
	}
}
