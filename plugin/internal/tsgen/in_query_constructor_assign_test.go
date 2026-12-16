package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// webpbMeta reads the live instance (this.field), so the constructor
// must assign in_query fields from the create() argument. Excluding
// them (the pre-live-instance behavior, when the closure captured p)
// made create({tag}) silently drop the value and the rendered
// request lost its query parameter.
func TestTsInQueryFieldAssignedFromCreateArgument(t *testing.T) {
	tag := fieldOpts(strField("tag", 1, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{InQuery: proto.Bool(true)}})
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Method: proto.String("GET"), Path: proto.String("/x?tag={tag}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{tag},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{msg}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGenerate(t, fd, all)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Contains(out, `Webpb.assign(p, this, ["tag"])`) {
		t.Fatalf("in_query field must not be excluded from the constructor assign:\n%s", out)
	}
	if !strings.Contains(out, "Webpb.assign(p, this, [])") {
		t.Fatalf("constructor assign must run with no exclusions for a pure in_query message:\n%s", out)
	}
}

// A user-omitted field (omitted: true) stays excluded, and a
// message-typed in_query field is re-created from the argument like
// any other message field (previously the omission skipped both the
// assign and the create() conversion).
func TestTsOmittedFieldStillExcludedInQueryMessageFieldConverted(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{
		Name:  proto.String("Inner"),
		Field: []*descriptorpb.FieldDescriptorProto{strField("name", 1, "")},
	}
	innerField := fieldOpts(tsStrField("inner", 2, ".p.Inner"), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{InQuery: proto.Bool(true)}})
	hidden := fieldOpts(strField("hidden", 3, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Omitted: proto.Bool(true)}})
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Method: proto.String("GET"), Path: proto.String("/x/{inner.name}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("id", 1, ""), innerField, hidden},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{msg, inner}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGenerate(t, fd, all)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, `Webpb.assign(p, this, ["hidden"])`) {
		t.Fatalf("omitted:true field must stay in the constructor exclusions:\n%s", out)
	}
	if !strings.Contains(out, "p?.inner && (this.inner = Inner.create(p.inner))") {
		t.Fatalf("message-typed in_query field must be converted via create():\n%s", out)
	}
}
