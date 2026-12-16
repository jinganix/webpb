package javagen_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/javagen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// `class A implements A` does not compile ("interface expected here" /
// cyclic inheritance), so a self-referencing implements entry must be
// rejected at generation for both messages and enums.
func TestJavaSelfImplementsRejected(t *testing.T) {
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Implements: []string{"M"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)},
	}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
	if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err == nil {
		t.Fatal("message implementing itself must be rejected")
	}

	enum := jEnum("E", "A", "B")
	o := &descriptorpb.EnumOptions{}
	proto.SetExtension(o, webpb.E_EOpts, &webpb.EnumOpts{Java: &webpb.JavaEnumOpts{Implements: []string{"E"}}})
	enum.Options = o
	fdE := jFileWithEnums(nil, []*descriptorpb.EnumDescriptorProto{enum})
	if _, err := javagen.NewGenerator().Generate(fdE, []protoreflect.FileDescriptor{fdE}); err == nil {
		t.Fatal("enum implementing itself must be rejected")
	}
}
