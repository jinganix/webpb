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

func validateMapFinal(t *testing.T, path string, fd protoreflect.FileDescriptor) error {
	t.Helper()
	group, err := commons.Of(path)
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	return core.Validation(group, fd.Messages().ByName("ListRequest"), []protoreflect.FileDescriptor{fd})
}

// sort={pageable.sort} is the standard pageable sort query: TS query(), Go
// Query() and the Java runtime expand a map into repeated `sort=field,value`
// parameters. Codegen must keep accepting it.
func TestValidationAcceptsEnumMapFinalAccessor(t *testing.T) {
	fd := mapFinalFile(t, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".p.Direction")
	if err := validateMapFinal(t, "/x?page={pageable.page}&sort={pageable.sort}", fd); err != nil {
		t.Fatalf("enum map final accessor must stay valid: %v", err)
	}
}

// Map finals of any value type were accepted before 0.0.45 and downstream
// protos still use them in query parameters, so codegen must keep accepting
// them there.
func TestValidationAcceptsStringMapFinalAccessor(t *testing.T) {
	fd := mapFinalFile(t, descriptorpb.FieldDescriptorProto_TYPE_STRING, "")
	if err := validateMapFinal(t, "/x?sort={pageable.sort}", fd); err != nil {
		t.Fatalf("string map final accessor must stay valid: %v", err)
	}
}

// Path segments have no agreed map rendering across runtimes (TS
// "[object Object]", Go "map[...]", Java coercion error), so map finals stay
// rejected in the path portion.
func TestValidationRejectsMapFinalInPathSegment(t *testing.T) {
	fd := mapFinalFile(t, descriptorpb.FieldDescriptorProto_TYPE_STRING, "")
	if err := validateMapFinal(t, "/x/{pageable.sort}", fd); err == nil {
		t.Fatal("map final in path segment must be rejected")
	}
}
