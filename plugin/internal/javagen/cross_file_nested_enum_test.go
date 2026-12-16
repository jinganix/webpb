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

type jResolver struct {
	byPath map[string]protoreflect.FileDescriptor
}

func (r *jResolver) FindFileByPath(p string) (protoreflect.FileDescriptor, error) {
	if fd, ok := r.byPath[p]; ok {
		return fd, nil
	}
	return nil, protoregistry.NotFound
}
func (r *jResolver) FindDescriptorByName(n protoreflect.FullName) (protoreflect.Descriptor, error) {
	return nil, protoregistry.NotFound
}

func jFileWithDeps(t *testing.T, name, pkg, javaPkg string, msgs []*descriptorpb.DescriptorProto, enums []*descriptorpb.EnumDescriptorProto, deps ...protoreflect.FileDescriptor) protoreflect.FileDescriptor {
	t.Helper()
	byPath := map[string]protoreflect.FileDescriptor{}
	p := &descriptorpb.FileDescriptorProto{
		Name: proto.String(name), Package: proto.String(pkg), Syntax: proto.String("proto2"),
		Options:     &descriptorpb.FileOptions{JavaPackage: proto.String(javaPkg)},
		MessageType: msgs, EnumType: enums,
	}
	for _, d := range deps {
		byPath[d.Path()] = d
		p.Dependency = append(p.Dependency, d.Path())
	}
	fd, err := protodesc.FileOptions{AllowUnresolvable: true}.New(p, &jResolver{byPath: byPath})
	if err != nil {
		t.Fatalf("build %s: %v", name, err)
	}
	return fd
}

func TestJavaCrossFileNestedEnumField(t *testing.T) {
	// A field typed by a nested enum declared in another file must
	// import the enclosing message and reference Outer.Kind; it used
	// to fail generation with "No import path found for: Kind".
	outer := &descriptorpb.DescriptorProto{
		Name:     proto.String("Outer"),
		EnumType: []*descriptorpb.EnumDescriptorProto{jEnum("Kind", "K1", "K2")},
	}
	fdO := jFileWithDeps(t, "o.proto", "po", "com.o", []*descriptorpb.DescriptorProto{outer}, nil)
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{
		jField("kind", 1, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".po.Outer.Kind", nil),
	}}
	fdM := jFileWithDeps(t, "m.proto", "pc", "com.m", []*descriptorpb.DescriptorProto{m}, nil, fdO)
	out, err := javagen.NewGenerator().Generate(fdM, []protoreflect.FileDescriptor{fdO, fdM})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	content := out["com/m/M.java"]
	if !strings.Contains(content, "import com.o.Outer;") || !strings.Contains(content, "private Outer.Kind kind;") {
		t.Fatalf("cross-file nested enum field must use Outer.Kind with Outer imported:\n%s", content)
	}
}

func TestJavaCrossFileEnumDefaultsKept(t *testing.T) {
	// Placeholder cross-file enum descriptors have empty value sets;
	// defaults must resolve against the real enum, not drop silently.
	fdE := jFileWithDeps(t, "e.proto", "pe", "com.e", nil, []*descriptorpb.EnumDescriptorProto{
		jEnum("Status", "ON", "OFF"), jEnum("Color", "RED", "GREEN"),
	})
	s := jField("s", 1, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".pe.Status", nil)
	s.DefaultValue = proto.String("OFF")
	c := jField("c", 2, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".pe.Color", nil)
	c.DefaultValue = proto.String("GREEN")
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{s, c}}
	fdM := jFileWithDeps(t, "m.proto", "pm", "com.m", []*descriptorpb.DescriptorProto{m}, nil, fdE)
	out, err := javagen.NewGenerator().Generate(fdM, []protoreflect.FileDescriptor{fdE, fdM})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	content := out["com/m/M.java"]
	if !strings.Contains(content, "private Status s = Status.OFF;") {
		t.Fatalf("cross-file string enum default OFF dropped:\n%s", content)
	}
	if !strings.Contains(content, "private Color c = Color.GREEN;") {
		t.Fatalf("cross-file numeric enum default GREEN dropped:\n%s", content)
	}
}

func TestJavaEmbeddedQueryPlaceholderRejected(t *testing.T) {
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Path: proto.String("/x?q=pre{v}post")}),
		Field:   []*descriptorpb.FieldDescriptorProto{jField("v", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil)},
	}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
	if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err == nil {
		t.Fatal("embedded query placeholder must be rejected at generation")
	}
}
