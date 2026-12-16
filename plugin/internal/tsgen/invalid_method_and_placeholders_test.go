package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestTsInvalidMethodRejected(t *testing.T) {
	// The Java processor splices the method into RequestMethod.<METHOD>;
	// a custom or malformed token would only fail later as uncompilable
	// controller code, so every generator rejects it at codegen.
	for _, method := range []string{`GE"T`, "GE T", "BREW", "QUERY", "get "} {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: msgOptsFor(&webpb.OptMessageOpts{Method: proto.String(method), Path: proto.String("/x")}),
			Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
		}
		fd := tsFile([]*descriptorpb.DescriptorProto{m}, nil)
		if _, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd}); err == nil {
			t.Fatalf("method %q must be rejected", method)
		}
	}
	// Standard methods stay accepted case-insensitively.
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Method: proto.String("delete")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{m}, nil)
	if _, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd}); err != nil {
		t.Fatalf("method delete must be accepted: %v", err)
	}
	_ = tsgen.NewGenerator
}

func TestTsAdjacentPlaceholdersAccepted(t *testing.T) {
	for _, path := range []string{"/x/{a}.{b}", "/x/{a}{b}"} {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: msgOptsFor(&webpb.OptMessageOpts{Method: proto.String("GET"), Path: proto.String(path)}),
			Field:   []*descriptorpb.FieldDescriptorProto{strField("a", 1, ""), strField("b", 2, "")},
		}
		fd := tsFile([]*descriptorpb.DescriptorProto{m}, nil)
		out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
		if err != nil {
			t.Fatalf("path %s: %v", path, err)
		}
		if !strings.Contains(out, "encodePathSegment(this.a)") || !strings.Contains(out, "encodePathSegment(this.b)") {
			t.Fatalf("path %s must substitute both placeholders:\n%s", path, out)
		}
	}
}

func TestTsObjectTypeNameRejected(t *testing.T) {
	// A class named Object shadows the global Object utility in its
	// module (TS2339-style shadowing); keep it reserved.
	m := &descriptorpb.DescriptorProto{Name: proto.String("Object"), Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}
	fd := tsFile([]*descriptorpb.DescriptorProto{m}, nil)
	if _, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd}); err == nil {
		t.Fatal("TS type Object must be rejected (shadows the global Object utility)")
	}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{
		{Name: proto.String("Object"), Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}},
	}}
	fd2 := tsFile([]*descriptorpb.DescriptorProto{outer}, nil)
	if _, err := tsGenerate(t, fd2, []protoreflect.FileDescriptor{fd2}); err == nil {
		t.Fatal("nested TS type Outer.Object must be rejected")
	}
}
