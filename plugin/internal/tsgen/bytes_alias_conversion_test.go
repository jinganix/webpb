package tsgen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func bytesField(name string, num int32) *descriptorpb.FieldDescriptorProto {
	return &descriptorpb.FieldDescriptorProto{
		Name:   proto.String(name),
		Number: proto.Int32(num),
		Label:  descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:   descriptorpb.FieldDescriptorProto_TYPE_BYTES.Enum(),
	}
}

// Bytes fields are Uint8Array in the class but base64 strings on the
// wire (Jackson / Go encoding/json). Generated fromAlias must decode
// and toWebpbAlias must encode scalar, repeated, and map-value bytes
// fields; passthrough made fromAlias leave a base64 string in a
// Uint8Array field and JSON.stringify(toWebpbAlias()) emit
// {"0":104,...} objects no server can read as bytes.
func TestTsBytesFieldsConvertBetweenAliasAndUint8Array(t *testing.T) {
	rep := bytesField("chunks", 2)
	rep.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	msg := &descriptorpb.DescriptorProto{Name: proto.String("Blob"), Field: []*descriptorpb.FieldDescriptorProto{
		bytesField("data", 1),
		rep,
	}}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{msg}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	for _, want := range []string{
		"Webpb.bytesFromAlias(p.data)",
		"(p.chunks as unknown[]).map((x) => Webpb.bytesFromAlias(x))",
		"Webpb.bytesToAlias(p.data)",
		"(p.chunks as unknown[]).map((x) => Webpb.bytesToAlias(x))",
	} {
		if !strings.Contains(out.MainTS, want) {
			t.Fatalf("generated code must contain %q:\n%s", want, out.MainTS)
		}
	}
}

// A bytes-only message (no aliases, no nested messages) must still
// take the converting fromAlias/toWebpbAlias paths, not the plain
// create/identity paths.
func TestTsBytesOnlyMessageUsesConvertingAliasPaths(t *testing.T) {
	msg := &descriptorpb.DescriptorProto{Name: proto.String("Blob"), Field: []*descriptorpb.FieldDescriptorProto{
		bytesField("data", 1),
	}}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{msg}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Contains(out.MainTS, "return Blob.create(data as IBlob)") {
		t.Fatalf("bytes-only fromAlias must decode, not create directly:\n%s", out.MainTS)
	}
	if !strings.Contains(out.MainTS, "Webpb.bytesFromAlias(p.data)") {
		t.Fatalf("bytes-only fromAlias must decode bytes:\n%s", out.MainTS)
	}
}
