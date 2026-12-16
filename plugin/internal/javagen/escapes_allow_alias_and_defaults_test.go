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

func TestJavaPathAndContextEscapes(t *testing.T) {
	for _, tc := range []struct{ name, path, ctx string }{
		{"quote", "/x\"y/{v}", ""},
		{"backslash", "/x\\z/{v}", ""},
		{"ctxquote", "/x/{v}", "a\"b"},
		{"ctxbackslash", "/x/{v}", "a\\b"},
	} {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: jMsgOpts(&webpb.OptMessageOpts{Path: proto.String(tc.path), Context: proto.String(tc.ctx)}),
			Field:   []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)},
		}
		fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
		out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
		if err != nil {
			t.Logf("%s: rejected: %v", tc.name, err)
			continue
		}
		for k, v := range out {
			t.Logf("%s %s:\n%s", tc.name, k, v)
			if strings.Contains(tc.path, "\"") && !strings.Contains(v, `\"y`) {
				t.Fatalf("%s: quote in path must be escaped in %s", tc.name, k)
			}
			if strings.Contains(tc.path, "\\z") && !strings.Contains(v, `\\z`) {
				t.Fatalf("%s: backslash in path must be escaped in %s", tc.name, k)
			}
		}
	}
}

func TestJavaStringDefaultEscapes(t *testing.T) {
	f := jStr8("s", 1)
	f.DefaultValue = proto.String("a\"b\\c\nd\te")
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	for k, v := range out {
		t.Logf("%s:\n%s", k, v)
		if strings.Contains(v, "a\"b") && !strings.Contains(v, `a\"b`) {
			t.Fatalf("string default quote must be escaped in %s", k)
		}
	}
}

func TestJavaStringEnumValueEscaped(t *testing.T) {
	enum := jEnum("Status", "ON", "OFF")
	eo := &descriptorpb.EnumOptions{}
	proto.SetExtension(eo, webpb.E_EOpts, &webpb.EnumOpts{Opt: &webpb.OptEnumOpts{StringValue: proto.Bool(true)}})
	enum.Options = eo
	vo := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(vo, webpb.E_VOpts, &webpb.EnumValueOpts{Opt: &webpb.OptEnumValueOpts{Value: proto.String("o\"n\\x\ny")}})
	enum.Value[0].Options = vo
	fd := jFileWithEnums(nil, []*descriptorpb.EnumDescriptorProto{enum})
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	for k, v := range out {
		t.Logf("%s:\n%s", k, v)
		if strings.Contains(v, `"o"n`) {
			t.Fatalf("string_value literal unescaped in %s", k)
		}
	}
}

func TestJavaAllowAliasEnum(t *testing.T) {
	enum := &descriptorpb.EnumDescriptorProto{Name: proto.String("E"), Options: &descriptorpb.EnumOptions{AllowAlias: proto.Bool(true)}, Value: []*descriptorpb.EnumValueDescriptorProto{
		{Name: proto.String("A"), Number: proto.Int32(0)},
		{Name: proto.String("B"), Number: proto.Int32(0)},
		{Name: proto.String("C"), Number: proto.Int32(1)},
	}}
	fd := jFileWithEnums(nil, []*descriptorpb.EnumDescriptorProto{enum})
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	for k, v := range out {
		t.Logf("%s:\n%s", k, v)
	}
}

func TestJavaDuplicateImplements(t *testing.T) {
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Implements: []string{"WebpbMessage"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)},
	}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Logf("duplicate implements rejected: %v", err)
		return
	}
	for k, v := range out {
		if strings.Count(v, "WebpbMessage") >= 2 && strings.Contains(v, "implements") {
			// Count only the implements clause line(s).
			for _, line := range strings.Split(v, "\n") {
				if strings.Count(line, "WebpbMessage") > 1 && strings.Contains(line, "implements") {
					t.Fatalf("duplicate implements emitted in %s: %s", k, line)
				}
			}
		}
	}
}

func TestJavaDuplicateEnumImplements(t *testing.T) {
	enum := jEnum("E", "A", "B")
	o := &descriptorpb.EnumOptions{}
	proto.SetExtension(o, webpb.E_EOpts, &webpb.EnumOpts{Java: &webpb.JavaEnumOpts{Implements: []string{"Enumeration"}}})
	enum.Options = o
	fd := jFileWithEnums(nil, []*descriptorpb.EnumDescriptorProto{enum})
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Logf("duplicate enum implements rejected: %v", err)
		return
	}
	for k, v := range out {
		for _, line := range strings.Split(v, "\n") {
			if strings.Contains(line, "implements") && strings.Count(line, "Enumeration") > 1 {
				t.Fatalf("duplicate enum implements emitted in %s: %s", k, line)
			}
		}
	}
}

func TestJavaBytesDefaultNonUtf8(t *testing.T) {
	f := jStr8("b", 1)
	f.Type = descriptorpb.FieldDescriptorProto_TYPE_BYTES.Enum()
	f.DefaultValue = proto.String("\\000\\377\\376abc")
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	for k, v := range out {
		if strings.Contains(v, "byte[]") && !strings.Contains(v, `java.util.Base64.getDecoder().decode("AP/+YWJj")`) {
			t.Fatalf("bytes default must render as Base64 literal in %s:\n%s", k, v)
		}
	}
}

func TestJavaGroupField(t *testing.T) {
	grp := &descriptorpb.DescriptorProto{Name: proto.String("MyGroup"), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}}
	gf := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("mygroup"), Number: proto.Int32(1),
		Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_GROUP.Enum(),
		TypeName: proto.String(".p.M.MyGroup"),
	}
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{gf}, NestedType: []*descriptorpb.DescriptorProto{grp}}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("group field must generate: %v", err)
	}
	found := false
	for _, v := range out {
		if strings.Contains(v, "M.MyGroup mygroup") {
			found = true
		}
	}
	if !found {
		t.Fatalf("group field must reference nested group type: %v", out)
	}
}
