package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// The generated webpbMeta() closure must format the path from the live
// instance, like the Go WebpbPath() and Java formatUrl() do. Binding the
// constructor argument instead froze the rendered path at create() time:
// mutating a field afterwards had no effect, and fromAlias (which builds
// an empty instance and assigns the decoded fields) rendered empty
// path segments.
func TestTsWebpbMetaPathReadsLiveInstance(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{
		Name:  proto.String("Inner"),
		Field: []*descriptorpb.FieldDescriptorProto{strField("name", 1, "")},
	}
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Method: proto.String("GET"), Path: proto.String("/x/{id}/{inner.name}?q={id}")}),
		Field: []*descriptorpb.FieldDescriptorProto{
			strField("id", 1, ""),
			tsStrField("inner", 2, ".p.Inner"),
		},
	}
	inner.NestedType = nil
	fd := tsFile([]*descriptorpb.DescriptorProto{m, inner}, nil)
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, "encodePathSegment(this.id)") {
		t.Fatalf("path placeholder must read this.id:\n%s", out)
	}
	if !strings.Contains(out, `Webpb.getter(this, "inner.name")`) {
		t.Fatalf("nested placeholder must read via getter(this, ...):\n%s", out)
	}
	if strings.Contains(out, "encodePathSegment(p?.") || strings.Contains(out, "Webpb.getter(p,") {
		t.Fatalf("webpbMeta path must not bind the constructor argument p:\n%s", out)
	}
}
