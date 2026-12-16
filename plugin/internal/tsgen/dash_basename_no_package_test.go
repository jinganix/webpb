package tsgen_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestTsDashBasenameNoPackageReference(t *testing.T) {
	dep, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("my-dep.proto"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Dep"), Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{tsStrField("d", 1, ".Dep")}}
	fd, err := protodesc.FileOptions{AllowUnresolvable: true}.New(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{m}, Dependency: []string{"my-dep.proto"},
	}, &tsResolver{byPath: map[string]protoreflect.FileDescriptor{"my-dep.proto": dep}})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{dep, fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Contains(out, "my-dep") && !strings.Contains(out, `"./my-dep"`) {
		t.Fatalf("dash must not leak into the TS identifier alias:\n%s", out)
	}
	if !strings.Contains(out, "my_dep.Dep") || !strings.Contains(out, "my_dep.IDep") {
		t.Fatalf("expected sanitized qualified refs my_dep.Dep/my_dep.IDep:\n%s", out)
	}
}
