package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

type tsResolver struct {
	byPath map[string]protoreflect.FileDescriptor
}

func (r *tsResolver) FindFileByPath(p string) (protoreflect.FileDescriptor, error) {
	if fd, ok := r.byPath[p]; ok {
		return fd, nil
	}
	return nil, protoregistry.NotFound
}
func (r *tsResolver) FindDescriptorByName(n protoreflect.FullName) (protoreflect.Descriptor, error) {
	return nil, protoregistry.NotFound
}

func tsFileP2(t *testing.T, name, pkg string, msgs []*descriptorpb.DescriptorProto, enums []*descriptorpb.EnumDescriptorProto, deps ...protoreflect.FileDescriptor) protoreflect.FileDescriptor {
	t.Helper()
	byPath := map[string]protoreflect.FileDescriptor{}
	p := &descriptorpb.FileDescriptorProto{
		Name: proto.String(name), Package: proto.String(pkg), Syntax: proto.String("proto2"),
		MessageType: msgs, EnumType: enums,
	}
	for _, d := range deps {
		byPath[d.Path()] = d
		p.Dependency = append(p.Dependency, d.Path())
	}
	fd, err := protodesc.FileOptions{AllowUnresolvable: true}.New(p, &tsResolver{byPath: byPath})
	if err != nil {
		t.Fatalf("build %s: %v", name, err)
	}
	return fd
}

func stringEnum(name string, values ...string) *descriptorpb.EnumDescriptorProto {
	e := tsEnum(name, values...)
	o := &descriptorpb.EnumOptions{}
	proto.SetExtension(o, webpb.E_EOpts, &webpb.EnumOpts{Opt: &webpb.OptEnumOpts{StringValue: proto.Bool(true)}})
	e.Options = o
	return e
}

func enumField(name string, num int32, typeName, def string) *descriptorpb.FieldDescriptorProto {
	f := strField(name, num, typeName)
	f.Type = descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum()
	f.DefaultValue = proto.String(def)
	return f
}

func TestTsNumericEnumDefaultDoesNotPanic(t *testing.T) {
	// protoreflect Value.Int() panics on enum-kind defaults; a numeric
	// enum field with [default = GREEN] must render = 1, not crash.
	enum := tsEnum("Color", "RED", "GREEN")
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{
		enumField("c", 1, ".p.Color", "GREEN"),
	}}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{m}, []*descriptorpb.EnumDescriptorProto{enum})
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, "c: Color | null = 1;") {
		t.Fatalf("numeric enum default must render as = 1:\n%s", out)
	}
}

func TestTsCrossFileEnumDefaultsResolved(t *testing.T) {
	// Cross-file enum types are placeholders (no values, Default()==0);
	// defaults must resolve against the real enum in the other file.
	fdE := tsFileP2(t, "e.proto", "pe", nil, []*descriptorpb.EnumDescriptorProto{
		stringEnum("Status", "ON", "OFF"), tsEnum("Color", "RED", "GREEN"),
	})
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{
		enumField("s", 1, ".pe.Status", "OFF"),
		enumField("c", 2, ".pe.Color", "GREEN"),
	}}
	fdM := tsFileP2(t, "m.proto", "pm", []*descriptorpb.DescriptorProto{m}, nil, fdE)
	out, err := tsGenerate(t, fdM, []protoreflect.FileDescriptor{fdE, fdM})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, "pe.Status.OFF") {
		t.Fatalf("cross-file string enum default must be Status.OFF:\n%s", out)
	}
	if !strings.Contains(out, "c: Color | null = 1;") && !strings.Contains(out, "= 1;") {
		t.Fatalf("cross-file numeric enum default must be 1:\n%s", out)
	}
}

func TestTsZeroDefaultsRendered(t *testing.T) {
	// Go templates treat 0/false as falsy; explicit zero defaults must
	// still emit initializers (hasDefault), not drop them.
	n := strField("n", 1, "")
	n.Type = descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()
	n.DefaultValue = proto.String("0")
	b := strField("b", 2, "")
	b.Type = descriptorpb.FieldDescriptorProto_TYPE_BOOL.Enum()
	b.DefaultValue = proto.String("false")
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{n, b}}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{m}, nil)
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, "n: number | null = 0;") || !strings.Contains(out, "b: boolean | null = false;") {
		t.Fatalf("zero/false defaults must render initializers:\n%s", out)
	}
}

func TestTsWellKnownTypesAreOpaque(t *testing.T) {
	// google.protobuf files are never generated (shouldIgnore), so WKT
	// fields must not import ./google.protobuf or call .create on it.
	for _, wkt := range []string{"Timestamp", "Duration", "Struct", "Empty"} {
		wm := &descriptorpb.DescriptorProto{Name: proto.String(wkt), Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}
		fdW := tsFileP2(t, "google/protobuf/"+wkt+".proto", "google.protobuf", []*descriptorpb.DescriptorProto{wm}, nil)
		f := tsStrField("f", 1, ".google.protobuf."+wkt)
		m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
		fdM := tsFileP2(t, "m"+wkt+".proto", "pm", []*descriptorpb.DescriptorProto{m}, nil, fdW)
		out, err := tsGenerate(t, fdM, []protoreflect.FileDescriptor{fdW, fdM})
		if err != nil {
			t.Fatalf("%s gen: %v", wkt, err)
		}
		if strings.Contains(out, "google.protobuf") || strings.Contains(out, "google_protobuf") {
			t.Fatalf("%s field must not reference the never-generated google.protobuf module:\n%s", wkt, out)
		}
		if !strings.Contains(out, "f?: unknown") {
			t.Fatalf("%s field must be opaque unknown like google.protobuf.Any:\n%s", wkt, out)
		}
	}
	// NullValue enum (WKT) as a field type.
	fdW := tsFileP2(t, "google/protobuf/struct.proto", "google.protobuf", nil, []*descriptorpb.EnumDescriptorProto{tsEnum("NullValue", "NULL_VALUE")})
	f := strField("n", 1, ".google.protobuf.NullValue")
	f.Type = descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum()
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fdM := tsFileP2(t, "mn.proto", "pm", []*descriptorpb.DescriptorProto{m}, nil, fdW)
	out, err := tsGenerate(t, fdM, []protoreflect.FileDescriptor{fdW, fdM})
	if err != nil {
		t.Fatalf("NullValue gen: %v", err)
	}
	if strings.Contains(out, "google.protobuf") {
		t.Fatalf("NullValue field must not import the never-generated google.protobuf module:\n%s", out)
	}
}

func TestTsEmbeddedQueryPlaceholderRejected(t *testing.T) {
	for _, path := range []string{"/x?q=pre{v}post", "/x?q={v}post", "/x?q=pre{v}"} {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: msgOptsFor(&webpb.OptMessageOpts{Path: proto.String(path)}),
			Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
		}
		fd := tsFile([]*descriptorpb.DescriptorProto{m}, nil)
		if _, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd}); err == nil {
			t.Fatalf("path %s: embedded query placeholder must be rejected, not emitted literally", path)
		}
	}
}

// A package merely containing the substring "google.protobuf" (here
// google.protobufish) is a user package, not a well-known type file:
// it must generate output instead of being silently skipped.
func TestTsProtobufishPackageNotIgnored(t *testing.T) {
	m := &descriptorpb.DescriptorProto{Name: proto.String("Thing"), Field: []*descriptorpb.FieldDescriptorProto{strField("name", 1, "")}}
	fd := tsFileP2(t, "c.proto", "google.protobufish", []*descriptorpb.DescriptorProto{m}, nil)
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, "class Thing") {
		t.Fatalf("google.protobufish must generate:\n%s", out)
	}
	// The real well-known package is still ignored.
	wkt := tsFileP2(t, "w.proto", "google.protobuf", []*descriptorpb.DescriptorProto{m}, nil)
	out, err = tsGenerate(t, wkt, []protoreflect.FileDescriptor{wkt})
	if err != nil {
		t.Fatalf("wkt gen: %v", err)
	}
	if strings.Contains(out, "class Thing") {
		t.Fatalf("google.protobuf must stay ignored:\n%s", out)
	}
}
