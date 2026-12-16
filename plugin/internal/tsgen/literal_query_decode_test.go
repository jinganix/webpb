package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Literal query segments are URL text: Java and Go append them raw,
// so %41 reaches the server as "A" and a raw '+' form-decodes to a
// space. The generated TS passes literals through query(), which
// would double-encode (%2541, %2B) and send different values than
// the other clients. The generator decodes the literal once so
// query() re-encodes it canonically to the same decoded value.
func TestTsLiteralQueryValueDecodedOnce(t *testing.T) {
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Method: proto.String("GET"), Path: proto.String("/x/{v}?lit=%41+a%2Bb&acc={v}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{msg}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGenerate(t, fd, all)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, `"lit": "A a+b"`) {
		t.Fatalf("literal query value must be decoded once (%%41->A, +->space, %%2B->+):\n%s", out)
	}
	// The static PATH constant keeps the raw template text; the
	// query object value must hold the decoded literal.
	if strings.Contains(out, `"lit": "%41`) || strings.Contains(out, `"lit": "A a%2Bb"`) {
		t.Fatalf("literal query value must not be double-encoded:\n%s", out)
	}
	if !strings.Contains(out, `"acc": this.v`) {
		t.Fatalf("accessor query value must stay bound to the live instance:\n%s", out)
	}
}

// Percent escapes that do not form valid UTF-8 text have no string
// form query() can re-encode to the same bytes; reject them at
// generation instead of emitting a client that sends different
// bytes than the Java/Go clients.
func TestTsLiteralQueryInvalidUtf8PercentRejected(t *testing.T) {
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Method: proto.String("GET"), Path: proto.String("/x/{v}?lit=%FF")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{msg}, nil)
	all := []protoreflect.FileDescriptor{fd}
	if _, err := tsGenerate(t, fd, all); err == nil {
		t.Fatal("literal query value with non-UTF-8 percent escape must be rejected")
	}
}
