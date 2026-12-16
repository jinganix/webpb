package tsgen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// protoc accepts invalid-UTF-8 proto2 string defaults ("\xff\xfe").
// Ranging over the value collapses each bad byte to U+FFFD, silently
// corrupting the default (and making distinct bytes identical). Each
// bad byte must survive as its \\u00XX code point.
func TestTsInvalidUtf8StringDefaultPreservedAsLatin1(t *testing.T) {
	f := tsStrField("s", 1, "")
	f.DefaultValue = proto.String("\xff\xfe")
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{m}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.MainTS, `"\u00ff\u00fe"`) {
		t.Fatalf("invalid bytes must emit as \\u00ff\\u00fe:\n%s", out.MainTS)
	}
}
