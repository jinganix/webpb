package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestTsStringEnumAndInt64StringDefaults(t *testing.T) {
	kindOpts := &descriptorpb.EnumOptions{}
	proto.SetExtension(kindOpts, webpb.E_EOpts, &webpb.EnumOpts{
		Opt: &webpb.OptEnumOpts{StringValue: proto.Bool(true)},
	})
	kind := &descriptorpb.EnumDescriptorProto{
		Name:    proto.String("Kind"),
		Options: kindOpts,
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("KIND_A"), Number: proto.Int32(0)},
			{Name: proto.String("KIND_B"), Number: proto.Int32(1)},
		},
	}
	enumField := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("kind"), Number: proto.Int32(2),
		Label:        descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:         descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(),
		TypeName:     proto.String(".pm.Kind"),
		DefaultValue: proto.String("KIND_B"),
	}
	bigField := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("big"), Number: proto.Int32(1),
		Label:        descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:         descriptorpb.FieldDescriptorProto_TYPE_INT64.Enum(),
		DefaultValue: proto.String("42"),
	}
	msg := &descriptorpb.DescriptorProto{
		Name:  proto.String("M"),
		Field: []*descriptorpb.FieldDescriptorProto{bigField, enumField},
	}
	fileOpts := &descriptorpb.FileOptions{}
	proto.SetExtension(fileOpts, webpb.E_FOpts, &webpb.FileOpts{
		Ts: &webpb.TsFileOpts{Int64AsString: proto.Bool(true)},
	})
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("pm.proto"), Package: proto.String("pm"), Syntax: proto.String("proto2"),
		Options:     fileOpts,
		MessageType: []*descriptorpb.DescriptorProto{msg},
		EnumType:    []*descriptorpb.EnumDescriptorProto{kind},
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
	if !strings.Contains(out.MainTS, `big?: string | null = "42"`) && !strings.Contains(out.MainTS, `= "42"`) {
		t.Fatalf("int64_as_string default must be quoted string:\n%s", out.MainTS)
	}
	if !strings.Contains(out.MainTS, "Kind.KIND_B") {
		t.Fatalf("string enum default must reference enum member:\n%s", out.MainTS)
	}
}
