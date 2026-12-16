package tsgen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// -0.0 must keep its sign in TS defaults (JS -0), matching Go/Java.
func TestTsNegativeZeroFloatDefaultKeepsSign(t *testing.T) {
	f := tsStrField("x", 1, "")
	f.Type = descriptorpb.FieldDescriptorProto_TYPE_FLOAT.Enum()
	f.DefaultValue = proto.String("-0.0")
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{m}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.MainTS, "x: number | null = -0;") {
		t.Fatalf("-0.0 default must render -0:\n%s", out.MainTS)
	}
}
