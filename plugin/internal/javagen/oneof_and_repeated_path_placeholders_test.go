package javagen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/javagen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func javaPathGen(t *testing.T, m *descriptorpb.DescriptorProto) (string, error) {
	t.Helper()
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		return "", err
	}
	for _, v := range out {
		return v, nil
	}
	return "", nil
}

func TestJavaOneofFinalPlaceholderGenerates(t *testing.T) {
	f := jField("f", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil)
	f.OneofIndex = proto.Int32(0)
	m := &descriptorpb.DescriptorProto{
		Name:      proto.String("M"),
		Options:   jMsgOpts(&webpb.OptMessageOpts{Path: proto.String("/x/{f}")}),
		Field:     []*descriptorpb.FieldDescriptorProto{f},
		OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("choice")}},
	}
	out, err := javaPathGen(t, m)
	if err != nil {
		t.Fatalf("oneof final placeholder must generate: %v", err)
	}
	if !strings.Contains(out, "WEBPB_PATH") {
		t.Fatalf("path constant missing:\n%s", out)
	}
}

func TestJavaRepeatedFinalPlaceholderGenerates(t *testing.T) {
	f := jField("items", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil)
	f.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Path: proto.String("/x/{items}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{f},
	}
	out, err := javaPathGen(t, m)
	if err != nil {
		t.Fatalf("repeated final placeholder must generate: %v", err)
	}
	if !strings.Contains(out, "WEBPB_PATH") {
		t.Fatalf("path constant missing:\n%s", out)
	}
}

func TestJavaExtremeIntDefaultsRender(t *testing.T) {
	cases := []struct {
		typ     descriptorpb.FieldDescriptorProto_Type
		def     string
		wantSub string
	}{
		{descriptorpb.FieldDescriptorProto_TYPE_INT64, "-9223372036854775808", "= -9223372036854775808L;"},
		{descriptorpb.FieldDescriptorProto_TYPE_UINT64, "18446744073709551615", "Long.parseUnsignedLong(\"18446744073709551615\")"},
		{descriptorpb.FieldDescriptorProto_TYPE_INT32, "-2147483648", "= -2147483648;"},
	}
	for _, c := range cases {
		f := jField("x", 1, c.typ, "", nil)
		f.DefaultValue = proto.String(c.def)
		m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
		out, err := javaPathGen(t, m)
		if err != nil {
			t.Fatalf("type %v def %s: %v", c.typ, c.def, err)
		}
		if !strings.Contains(out, c.wantSub) {
			t.Fatalf("type %v def %s must render %q:\n%s", c.typ, c.def, c.wantSub, out)
		}
	}
}
