package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestTsDecoratorNameCollision(t *testing.T) {
	fileOpts := &descriptorpb.FileOptions{}
	proto.SetExtension(fileOpts, webpb.E_FOpts, &webpb.FileOpts{Ts: &webpb.TsFileOpts{ValidationDecorators: proto.Bool(true)}})
	f := fieldOpts(strField("a", 1, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Valid: &webpb.FieldValidation{MinLen: proto.Int64(1)}}})
	msg := &descriptorpb.DescriptorProto{Name: proto.String("MinLength"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		Options: fileOpts, MessageType: []*descriptorpb.DescriptorProto{msg},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err == nil {
		t.Fatalf("decorator import MinLength collides with class MinLength, must be rejected:\n%s", out.MainTS)
	}
}

func TestTsDecoratorReuseAcrossFields(t *testing.T) {
	fileOpts := &descriptorpb.FileOptions{}
	proto.SetExtension(fileOpts, webpb.E_FOpts, &webpb.FileOpts{Ts: &webpb.TsFileOpts{ValidationDecorators: proto.Bool(true)}})
	mk := func(name string, num int32) *descriptorpb.FieldDescriptorProto {
		return fieldOpts(strField(name, num, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Valid: &webpb.FieldValidation{MinLen: proto.Int64(1)}}})
	}
	msg := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{mk("a", 1), mk("b", 2)}}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		Options: fileOpts, MessageType: []*descriptorpb.DescriptorProto{msg},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("repeated decorator must reuse one import: %v", err)
	}
	if !strings.Contains(out.MainTS, "@MinLength(1)") {
		t.Fatalf("expected decorator in output:\n%s", out.MainTS)
	}
}
