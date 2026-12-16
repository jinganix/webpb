package javagen

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func buildJavaPathFile(t *testing.T, path string) (msgGen *MessageGenerator, messageName string) {
	t.Helper()
	options := &descriptorpb.MessageOptions{}
	proto.SetExtension(options, webpb.E_MOpts, &webpb.MessageOpts{
		Opt: &webpb.OptMessageOpts{Method: proto.String("GET"), Path: proto.String(path)},
	})
	protoFile := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("BadPath.proto"),
		Package: proto.String("badpath"),
		Syntax:  proto.String("proto2"),
		Options: &descriptorpb.FileOptions{
			JavaPackage: proto.String("badpath"),
		},
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name:    proto.String("Demo"),
				Options: options,
				Field: []*descriptorpb.FieldDescriptorProto{
					{
						Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
						Name:     proto.String("id"),
						Number:   proto.Int32(1),
						Type:     descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(),
						JsonName: proto.String("id"),
					},
					{
						Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
						Name:     proto.String("term"),
						Number:   proto.Int32(2),
						Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
						JsonName: proto.String("term"),
					},
				},
			},
		},
	}
	fd, err := protodesc.NewFile(protoFile, nil)
	if err != nil {
		t.Fatalf("build descriptor: %v", err)
	}
	gen, err := NewMessageGenerator(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("new generator: %v", err)
	}
	return gen, "Demo"
}

// The Go and TS generators reject unbalanced placeholder braces while
// parsing the path; the Java generator must fail at codegen too instead of
// emitting a meta that only fails at runtime with a generic message.
func TestGenerateRejectsUnbalancedBracesInPath(t *testing.T) {
	gen, _ := buildJavaPathFile(t, "/items/{id")
	descriptor := gen.fileDescriptor.Messages().Get(0)
	if _, err := gen.Generate(descriptor); err == nil {
		t.Fatal("expected error for unbalanced braces, got none")
	} else if !strings.Contains(err.Error(), "unbalanced braces") {
		t.Fatalf("expected unbalanced braces error, got: %v", err)
	}
}

func TestGenerateAcceptsBalancedPath(t *testing.T) {
	gen, _ := buildJavaPathFile(t, "/items/{id}?q={term}")
	descriptor := gen.fileDescriptor.Messages().Get(0)
	if _, err := gen.Generate(descriptor); err != nil {
		t.Fatalf("balanced path should generate: %v", err)
	}
}
