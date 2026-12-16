package tsgen_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func tsPathGen(t *testing.T, m *descriptorpb.DescriptorProto) (string, error) {
	t.Helper()
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{m},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		return "", err
	}
	return out.MainTS, nil
}

// oneof member as the final path placeholder.
func TestTsOneofFinalPlaceholderGenerates(t *testing.T) {
	f := tsStrField("f", 1, "")
	f.OneofIndex = proto.Int32(0)
	m := &descriptorpb.DescriptorProto{
		Name:      proto.String("M"),
		Options:   msgOptsFor(&webpb.OptMessageOpts{Path: proto.String("/x/{f}")}),
		Field:     []*descriptorpb.FieldDescriptorProto{f},
		OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("choice")}},
	}
	out, err := tsPathGen(t, m)
	if err != nil {
		t.Fatalf("oneof final placeholder must generate: %v", err)
	}
	if out == "" {
		t.Fatal("empty output")
	}
}

// repeated scalar as the final path placeholder.
func TestTsRepeatedFinalPlaceholderGenerates(t *testing.T) {
	f := tsStrField("items", 1, "")
	f.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Path: proto.String("/x/{items}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{f},
	}
	out, err := tsPathGen(t, m)
	if err != nil {
		t.Fatalf("repeated final placeholder must generate: %v", err)
	}
	if out == "" {
		t.Fatal("empty output")
	}
}
