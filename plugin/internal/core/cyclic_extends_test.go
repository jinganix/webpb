package core_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/core"
	"github.com/jinganix/webpb/plugin/internal/gogen"
	"github.com/jinganix/webpb/plugin/internal/javagen"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func cyclicExtendsFile(t *testing.T, extendsOf map[string]string) protoreflect.FileDescriptor {
	t.Helper()
	mk := func(name string, num int32) *descriptorpb.DescriptorProto {
		m := &descriptorpb.DescriptorProto{
			Name:  proto.String(name),
			Field: []*descriptorpb.FieldDescriptorProto{strField(name+"_f", num)},
		}
		if target, ok := extendsOf[name]; ok {
			opts := &descriptorpb.MessageOptions{}
			proto.SetExtension(opts, webpb.E_MOpts, &webpb.MessageOpts{
				Opt: &webpb.OptMessageOpts{Extends: proto.String(target)},
			})
			m.Options = opts
		}
		return m
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name:        proto.String("c.proto"),
		Package:     proto.String("p"),
		Syntax:      proto.String("proto3"),
		Options:     &descriptorpb.FileOptions{JavaPackage: proto.String("com.example.p"), GoPackage: proto.String("example.com/p;p")},
		MessageType: []*descriptorpb.DescriptorProto{mk("A", 1), mk("B", 1), mk("C", 1)},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return fd
}

func strField(name string, num int32) *descriptorpb.FieldDescriptorProto {
	return &descriptorpb.FieldDescriptorProto{
		Name:     proto.String(name),
		Number:   proto.Int32(num),
		Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
		JsonName: proto.String(name),
	}
}

// A extends B, B extends A (and A extends A): the extends clause is a
// free-form string protoc does not validate, and every generator would
// emit uncompilable inheritance (Java "cyclic inheritance", TS
// `class A extends B` + `class B extends A` TDZ crash). Reject instead.
func TestCyclicExtendsRejected(t *testing.T) {
	cases := []struct {
		extends map[string]string
		cyclic  []string
	}{
		{map[string]string{"A": "B", "B": "A"}, []string{"A", "B"}},
		{map[string]string{"A": "A"}, []string{"A"}},
		{map[string]string{"A": "B", "B": "C", "C": "A"}, []string{"A", "B", "C"}},
	}
	for _, tc := range cases {
		fd := cyclicExtendsFile(t, tc.extends)
		all := []protoreflect.FileDescriptor{fd}
		for _, name := range tc.cyclic {
			msg := core.ResolveMessage(all, name)
			if msg == nil {
				t.Fatalf("missing %s", name)
			}
			err := core.CheckDuplicatedFields(all, msg)
			if err == nil || !strings.Contains(err.Error(), "cyclic") {
				t.Fatalf("extends %v: message %s must be rejected as cyclic, got err=%v", tc.extends, name, err)
			}
		}
		// Every generator surfaces the rejection instead of emitting code.
		if _, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd); err == nil {
			t.Fatalf("extends %v: TS generator must reject", tc.extends)
		}
		if _, err := javagen.NewGenerator().Generate(fd, all); err == nil {
			t.Fatalf("extends %v: Java generator must reject", tc.extends)
		}
		if _, err := gogen.NewGenerator().Generate(all, fd, gogen.Options{}); err == nil {
			t.Fatalf("extends %v: Go generator must reject", tc.extends)
		}
	}
}
