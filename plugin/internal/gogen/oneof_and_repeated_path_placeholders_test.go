package gogen_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/gogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func goPathGen(t *testing.T, m *descriptorpb.DescriptorProto) (string, error) {
	t.Helper()
	p := goFileProto("a.proto", "p", "example.com/p;p", m)
	fd := goBuildFile(t, p)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		return "", err
	}
	return out.Content, nil
}

// oneof member as the final path placeholder.
func TestGoOneofFinalPlaceholderGenerates(t *testing.T) {
	f := msgField("f", 1, "")
	f.OneofIndex = proto.Int32(0)
	m := &descriptorpb.DescriptorProto{
		Name:      proto.String("M"),
		Options:   msgOptsP(&webpb.OptMessageOpts{Path: proto.String("/x/{f}")}),
		Field:     []*descriptorpb.FieldDescriptorProto{f},
		OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("choice")}},
	}
	out, err := goPathGen(t, m)
	if err != nil {
		t.Fatalf("oneof final placeholder must generate: %v", err)
	}
	if out == "" {
		t.Fatal("empty output")
	}
}

// repeated scalar as the final path placeholder.
func TestGoRepeatedFinalPlaceholderGenerates(t *testing.T) {
	f := msgField("items", 1, "")
	f.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsP(&webpb.OptMessageOpts{Path: proto.String("/x/{items}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{f},
	}
	out, err := goPathGen(t, m)
	if err != nil {
		t.Fatalf("repeated final placeholder must generate: %v", err)
	}
	if out == "" {
		t.Fatal("empty output")
	}
}
