package tsgen_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// A raw '#' in a path template or context starts the URL fragment, which
// HTTP clients never send to the server, so the generated endpoint could
// never match. All generators must reject it at codegen time (the shared
// SegmentGroup parser rejects path templates; the context is checked
// explicitly). Percent-encoded %23 remains a literal.
func TestTsFragmentInPathOrContextRejected(t *testing.T) {
	for _, tc := range []struct {
		name    string
		path    string
		context string
	}{
		{"path fragment", "/x/{id}#frag", ""},
		{"context fragment", "/x/{id}", "/api#v1"},
	} {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: msgOptsFor(&webpb.OptMessageOpts{Method: proto.String("GET"), Path: proto.String(tc.path), Context: proto.String(tc.context)}),
			Field:   []*descriptorpb.FieldDescriptorProto{strField("id", 1, "")},
		}
		fd := tsFile([]*descriptorpb.DescriptorProto{m}, nil)
		all := []protoreflect.FileDescriptor{fd}
		if _, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd); err == nil {
			t.Errorf("%s: expected rejection", tc.name)
		}
	}

	// %23 is the literal form and must generate.
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Method: proto.String("GET"), Path: proto.String("/x/{id}%23frag")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("id", 1, "")},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{m}, nil)
	all := []protoreflect.FileDescriptor{fd}
	if _, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd); err != nil {
		t.Errorf("percent-encoded fragment must generate: %v", err)
	}
}
