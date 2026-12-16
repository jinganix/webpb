package gogen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/gogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestGoAllKindExtremeDefaults(t *testing.T) {
	mk := func(name string, num int32, typ descriptorpb.FieldDescriptorProto_Type, def string) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{
			Name: proto.String(name), Number: proto.Int32(num),
			Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: typ.Enum(), DefaultValue: proto.String(def),
		}
	}
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{
		mk("u32", 1, descriptorpb.FieldDescriptorProto_TYPE_UINT32, "4294967295"),
		mk("f32", 2, descriptorpb.FieldDescriptorProto_TYPE_FIXED32, "4294967295"),
		mk("i32min", 3, descriptorpb.FieldDescriptorProto_TYPE_INT32, "-2147483648"),
		mk("u64", 4, descriptorpb.FieldDescriptorProto_TYPE_UINT64, "18446744073709551615"),
		mk("i64min", 5, descriptorpb.FieldDescriptorProto_TYPE_INT64, "-9223372036854775808"),
		mk("dmin", 6, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, "5e-324"),
		mk("fmin", 7, descriptorpb.FieldDescriptorProto_TYPE_FLOAT, "1e-45"),
		mk("data", 8, descriptorpb.FieldDescriptorProto_TYPE_BYTES, "hi"),
	}}
	p := &descriptorpb.FileDescriptorProto{Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"), MessageType: []*descriptorpb.DescriptorProto{m}}
	fd := goBuildFile(t, p)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	for _, want := range []string{
		"webpbPtr(uint32(4294967295))",
		"webpbPtr(int32(-2147483648))",
		"webpbPtr(uint64(18446744073709551615))",
		"webpbPtr(int64(-9223372036854775808))",
		"webpbPtr(float64(5e-324))",
		"webpbPtr(float32(1.401298464324817e-45))",
		`[]byte("hi")`,
	} {
		if !strings.Contains(out.Content, want) {
			t.Fatalf("expected %q in output:\n%s", want, out.Content)
		}
	}
}
