package javagen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/javagen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestJavaUint32HugeDefaults(t *testing.T) {
	mk := func(name string, num int32, typ descriptorpb.FieldDescriptorProto_Type, def string) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{
			Name: proto.String(name), Number: proto.Int32(num),
			Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: typ.Enum(), DefaultValue: proto.String(def),
		}
	}
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{
		mk("u32", 1, descriptorpb.FieldDescriptorProto_TYPE_UINT32, "3000000000"),
		mk("f32", 2, descriptorpb.FieldDescriptorProto_TYPE_FIXED32, "4294967295"),
		mk("small", 3, descriptorpb.FieldDescriptorProto_TYPE_UINT32, "42"),
		mk("i32min", 4, descriptorpb.FieldDescriptorProto_TYPE_INT32, "-2147483648"),
		mk("dmin", 5, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, "5e-324"),
		mk("fmin", 6, descriptorpb.FieldDescriptorProto_TYPE_FLOAT, "1e-45"),
	}}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	joined := ""
	for _, v := range out {
		joined += v
	}
	t.Logf("out:\n%s", joined)
	for _, want := range []string{`Integer.parseUnsignedInt("3000000000")`, `Integer.parseUnsignedInt("4294967295")`, "= 42;", "= -2147483648;", "5e-324", "1e-45f"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in output", want)
		}
	}
	if strings.Contains(joined, "= 3000000000;") || strings.Contains(joined, "= 4294967295;") {
		t.Fatalf("uint32 default above int range must not be a bare literal:\n%s", joined)
	}
}
