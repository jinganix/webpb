package javagen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/javagen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// A nested type in a file without a proto package keeps its dotted Java
// name. Stripping the "empty package" prefix used to turn Outer.Inner into
// OuterInner, a type javac cannot resolve.
func TestJavaDefaultPackageNestedFieldTypeKeepsDottedName(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{inner}}
	holder := &descriptorpb.DescriptorProto{
		Name:  proto.String("Holder"),
		Field: []*descriptorpb.FieldDescriptorProto{jField("x", 1, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".Outer.Inner", nil)},
	}
	fd := jFileWithDeps(t, "no_pkg.proto", "", "", []*descriptorpb.DescriptorProto{outer, holder}, nil)
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	var content string
	for name, value := range out {
		if strings.HasSuffix(name, "Holder.java") {
			content = value
		}
	}
	if content == "" {
		t.Fatalf("no Holder.java generated, got %v", out)
	}
	if strings.Contains(content, "OuterInner") {
		t.Fatalf("nested default-package type must not be flattened:\n%s", content)
	}
	if !strings.Contains(content, "Outer.Inner x") {
		t.Fatalf("field must use the dotted nested type name:\n%s", content)
	}
}
