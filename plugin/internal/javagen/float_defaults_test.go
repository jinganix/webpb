package javagen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/javagen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func javaFloatDefaultFile(t *testing.T, typ descriptorpb.FieldDescriptorProto_Type, def string) string {
	t.Helper()
	f := jField("x", 1, typ, "", nil)
	f.DefaultValue = proto.String(def)
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	for _, content := range out {
		return content
	}
	t.Fatal("no output")
	return ""
}

// An integral double default must render as a decimal literal: the field
// type is boxed Double, and `Double d = 2` does not compile in Java.
func TestJavaIntegralDoubleDefaultRendersDecimal(t *testing.T) {
	out := javaFloatDefaultFile(t, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, "2.0")
	if !strings.Contains(out, "= 2.0;") {
		t.Fatalf("integral double default must render 2.0:\n%s", out)
	}
}

// -0.0 must keep its sign in both float and double defaults.
func TestJavaNegativeZeroDefaultsKeepSign(t *testing.T) {
	out := javaFloatDefaultFile(t, descriptorpb.FieldDescriptorProto_TYPE_FLOAT, "-0.0")
	if !strings.Contains(out, "= -0f;") {
		t.Fatalf("float -0.0 default must render -0f:\n%s", out)
	}
	out = javaFloatDefaultFile(t, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, "-0.0")
	if !strings.Contains(out, "= -0.0;") {
		t.Fatalf("double -0.0 default must render -0.0 (not -0, which does not compile and loses the sign):\n%s", out)
	}
}
