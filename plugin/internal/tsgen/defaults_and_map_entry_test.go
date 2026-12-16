package tsgen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestTsFloatBytesAndUint64Defaults(t *testing.T) {
	mk := func(name string, num int32, typ descriptorpb.FieldDescriptorProto_Type, def string) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{
			Name: proto.String(name), Number: proto.Int32(num),
			Label:        descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:         typ.Enum(),
			DefaultValue: proto.String(def),
		}
	}
	msg := &descriptorpb.DescriptorProto{
		Name: proto.String("M"),
		Field: []*descriptorpb.FieldDescriptorProto{
			mk("fscore", 1, descriptorpb.FieldDescriptorProto_TYPE_FLOAT, "1.5"),
			mk("dscore", 2, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, "2.25"),
			mk("data", 3, descriptorpb.FieldDescriptorProto_TYPE_BYTES, "hi"),
			mk("big", 4, descriptorpb.FieldDescriptorProto_TYPE_UINT64, "18446744073709551615"),
			mk("inf_score", 5, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, "inf"),
		},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("pm.proto"), Package: proto.String("pm"), Syntax: proto.String("proto2"),
		MessageType: []*descriptorpb.DescriptorProto{msg},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	files := []protoreflect.FileDescriptor{fd}
	ctx := tsgen.NewGeneratorContext(files, files)
	out, err := tsgen.NewGenerator().Generate(ctx, fd)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	t.Logf("out:\n%s", out.MainTS)
	for _, want := range []string{"= 1.5", "= 2.25", "18446744073709551615", "Infinity"} {
		if !strings.Contains(out.MainTS, want) {
			t.Fatalf("expected %q in output:\n%s", want, out.MainTS)
		}
	}
	if !strings.Contains(out.MainTS, "new Uint8Array([104, 105])") {
		t.Fatalf("bytes default must become Uint8Array:\n%s", out.MainTS)
	}
}

func TestTsMapEntrySnakeCaseSkipped(t *testing.T) {
	// map field status_by_code: protoc names the entry StatusByCodeEntry.
	entry := &descriptorpb.DescriptorProto{
		Name: proto.String("StatusByCodeEntry"),
		Field: []*descriptorpb.FieldDescriptorProto{
			{
				Name: proto.String("key"), Number: proto.Int32(1),
				Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:  descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(),
			},
			{
				Name: proto.String("value"), Number: proto.Int32(2),
				Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:  descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			},
		},
		Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
	}
	mapField := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("status_by_code"), Number: proto.Int32(1),
		Label:    descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
		TypeName: proto.String(".pm.M.StatusByCodeEntry"),
	}
	msg := &descriptorpb.DescriptorProto{
		Name:       proto.String("M"),
		Field:      []*descriptorpb.FieldDescriptorProto{mapField},
		NestedType: []*descriptorpb.DescriptorProto{entry},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("pm.proto"), Package: proto.String("pm"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{msg},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	files := []protoreflect.FileDescriptor{fd}
	ctx := tsgen.NewGeneratorContext(files, files)
	out, err := tsgen.NewGenerator().Generate(ctx, fd)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if strings.Contains(out.MainTS, "StatusByCodeEntry") && strings.Contains(out.MainTS, "export namespace M") {
		// The map type Record<...> must not reference the entry class, and
		// no nested entry class may be emitted inside namespace M.
		if strings.Contains(out.MainTS, "class StatusByCodeEntry") {
			t.Fatalf("map entry class must be skipped:\n%s", out.MainTS)
		}
	}
	if strings.Contains(out.MainTS, "class StatusByCodeEntry") {
		t.Fatalf("map entry class must be skipped:\n%s", out.MainTS)
	}
}
