package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// A literal empty query value (?q=) parses as a key-less flag segment
// whose value is "q=". The TS runtime's query() percent-encodes that
// '=', so a generated client would send ?q%3D (parameter name "q=")
// while the Java/Go generators emit ?q= verbatim. The shared SegmentGroup
// parser rejects the segment for every generator, so TS must fail here
// too instead of generating a client that addresses a different
// parameter than the template.
func TestTsEmptyQueryValueRejected(t *testing.T) {
	build := func(path string) protoreflect.FileDescriptor {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: msgOptsFor(&webpb.OptMessageOpts{Path: proto.String(path)}),
			Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
		}
		return tsFile([]*descriptorpb.DescriptorProto{m}, nil)
	}
	for _, path := range []string{"/x/{v}?q=", "/x/{v}?=", "/x/{v}?q=&r={v}"} {
		fd := build(path)
		_, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
		if err == nil {
			t.Fatalf("path %q: empty query value must be rejected for TS, got generated output", path)
		}
		if !strings.Contains(err.Error(), "empty value") {
			t.Fatalf("path %q: error should explain the empty value, got %v", path, err)
		}
	}
	// The flag form without '=' stays valid.
	fd := build("/x/{v}?q")
	if _, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd}); err != nil {
		t.Fatalf("flag segment ?q must stay valid, got %v", err)
	}
}
