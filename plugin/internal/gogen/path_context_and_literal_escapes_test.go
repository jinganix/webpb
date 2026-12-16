package gogen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/gogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestGoFromAliasAnyCollision(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsP(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("type", 1, "")},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	other := &descriptorpb.DescriptorProto{Name: proto.String("BaseFromAliasAny"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
	fd := goFile(base, sub, other)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err == nil {
		t.Fatalf("BaseFromAliasAny collision must be rejected, got:\n%s", out.Content)
	}
	_ = strings.Contains
}

func TestGoPathAndContextEscapes(t *testing.T) {
	for _, tc := range []struct{ name, path, ctx string }{
		{"quote", "/x\"y/{v}", ""},
		{"backslash", "/x\\z/{v}", ""},
		{"ctxquote", "/x/{v}", "a\"b"},
		{"noplaceholder", "/x\"y\\z", ""},
	} {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: msgOptsP(&webpb.OptMessageOpts{Path: proto.String(tc.path), Context: proto.String(tc.ctx)}),
			Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
		}
		fd := goFile(m)
		out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
		if err != nil {
			t.Logf("%s: rejected: %v", tc.name, err)
			continue
		}
		t.Logf("%s generated:\n%s", tc.name, out.Content)
		// Go literals are %q-escaped: a raw quote/backslash would break
		// go/format (already applied by Generate) or corrupt the path.
		if strings.Contains(tc.path, "\"") && !strings.Contains(out.Content, `\"y`) {
			t.Fatalf("%s: quote in path must be escaped:\n%s", tc.name, out.Content)
		}
		if strings.Contains(tc.path, "\\z") && !strings.Contains(out.Content, `\\z`) {
			t.Fatalf("%s: backslash in path must be escaped:\n%s", tc.name, out.Content)
		}
	}
}

func TestGoStringDefaultEscapes(t *testing.T) {
	f := msgField("s", 1, "")
	f.Label = descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()
	f.DefaultValue = proto.String("a\"b\\c\nd\te")
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	p := &descriptorpb.FileDescriptorProto{Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"), MessageType: []*descriptorpb.DescriptorProto{m}}
	fd := goBuildFile(t, p)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	t.Logf("default output:\n%s", out.Content)
	if !strings.Contains(out.Content, `a\"b\\c\nd\te`) && !strings.Contains(out.Content, "a\\\"b\\\\c\\nd\\te") {
		t.Fatalf("string default must be Go-escaped:\n%s", out.Content)
	}
}

func TestGoLiteralQuerySlashPreserved(t *testing.T) {
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsP(&webpb.OptMessageOpts{Path: proto.String("/x?format=text/plain")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	fd := goFile(m)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, `webpb.JoinQuery("?", "format=text/plain")`) {
		t.Fatalf("literal query slash must be preserved verbatim as one segment:\n%s", out.Content)
	}
}

func TestGoBytesDefaultNonUtf8(t *testing.T) {
	f := msgField("b", 1, "")
	f.Type = descriptorpb.FieldDescriptorProto_TYPE_BYTES.Enum()
	f.DefaultValue = proto.String("\\000\\377\\376abc")
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	p := &descriptorpb.FileDescriptorProto{Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"), MessageType: []*descriptorpb.DescriptorProto{m}}
	fd := goBuildFile(t, p)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	t.Logf("bytes default output:\n%s", out.Content)
	if !strings.Contains(out.Content, "\\x00\\xff\\xfeabc") {
		t.Fatalf("bytes default must escape non-printable bytes:\n%s", out.Content)
	}
}

func TestGoGroupField(t *testing.T) {
	grp := &descriptorpb.DescriptorProto{Name: proto.String("MyGroup"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
	gf := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("mygroup"), Number: proto.Int32(1),
		Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_GROUP.Enum(),
		TypeName: proto.String(".p.M.MyGroup"),
	}
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{gf}, NestedType: []*descriptorpb.DescriptorProto{grp}}
	p := &descriptorpb.FileDescriptorProto{Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"), MessageType: []*descriptorpb.DescriptorProto{m}}
	fd := goBuildFile(t, p)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("group field must generate: %v", err)
	}
	if !strings.Contains(out.Content, "*M_MyGroup") {
		t.Fatalf("group field must reference the nested group type:\n%s", out.Content)
	}
	t.Logf("group err=%v out=%s", err, func() string {
		if out == nil {
			return ""
		}
		return out.Content
	}())
}
