package javagen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/javagen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// protoc accepts invalid-UTF-8 proto2 string defaults ("\xff\xfe").
// Ranging over the value collapses each bad byte to U+FFFD, silently
// corrupting the default. Each bad byte must survive as its \\u00XX
// code point, like the TS generator.
func TestJavaInvalidUtf8StringDefaultPreservedAsLatin1(t *testing.T) {
	f := jField("s", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil)
	f.DefaultValue = proto.String("\xff\xfe")
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	content := out["com/example/p/M.java"]
	if !strings.Contains(content, `"\u00ff\u00fe"`) {
		t.Fatalf("invalid bytes must emit as \\u00ff\\u00fe:\n%s", content)
	}
}
