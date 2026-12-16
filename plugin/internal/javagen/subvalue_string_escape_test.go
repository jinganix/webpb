package javagen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/javagen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

type probeResolver struct {
	files map[string]protoreflect.FileDescriptor
}

func (r probeResolver) FindFileByPath(p string) (protoreflect.FileDescriptor, error) {
	if fd, ok := r.files[p]; ok {
		return fd, nil
	}
	return nil, protoregistry.NotFound
}
func (r probeResolver) FindDescriptorByName(n protoreflect.FullName) (protoreflect.Descriptor, error) {
	return nil, protoregistry.NotFound
}

func TestJavaSubValueStringEscaped(t *testing.T) {
	msgOpts := func(opt *webpb.OptMessageOpts) *descriptorpb.MessageOptions {
		mo := &descriptorpb.MessageOptions{}
		proto.SetExtension(mo, webpb.E_MOpts, &webpb.MessageOpts{Opt: opt})
		return mo
	}
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOpts(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field: []*descriptorpb.FieldDescriptorProto{{
			Name: proto.String("type"), Number: proto.Int32(1),
			Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:  descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
		}},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOpts(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{`a"b\c`}}),
		Field: []*descriptorpb.FieldDescriptorProto{{
			Name: proto.String("v"), Number: proto.Int32(1),
			Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:  descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(),
		}},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("t.proto"), Package: proto.String("test.x"), Syntax: proto.String("proto3"),
		Options:     &descriptorpb.FileOptions{JavaPackage: proto.String("test.x")},
		MessageType: []*descriptorpb.DescriptorProto{base, sub},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	g, err := javagen.NewMessageGenerator(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("msggen: %v", err)
	}
	out, err := g.Generate(fd.Messages().Get(1))
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	t.Logf("java sub:\n%s", out)
	if !strings.Contains(out, `@WebpbSubValue("a\"b\\c")`) {
		t.Fatalf("sub_value must be escaped in Java string literal:\n%s", out)
	}
	_ = probeResolver{}
}
