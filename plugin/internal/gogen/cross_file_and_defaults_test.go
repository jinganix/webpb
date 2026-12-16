package gogen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/gogen"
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
	for _, fd := range r.files {
		msgs := fd.Messages()
		for i := 0; i < msgs.Len(); i++ {
			if msgs.Get(i).FullName() == n {
				return msgs.Get(i), nil
			}
		}
	}
	return nil, protoregistry.NotFound
}

func msgOptsP(opt *webpb.OptMessageOpts) *descriptorpb.MessageOptions {
	mo := &descriptorpb.MessageOptions{}
	proto.SetExtension(mo, webpb.E_MOpts, &webpb.MessageOpts{Opt: opt})
	return mo
}

func fieldP(name string, num int32, typ descriptorpb.FieldDescriptorProto_Type) *descriptorpb.FieldDescriptorProto {
	return &descriptorpb.FieldDescriptorProto{
		Name: proto.String(name), Number: proto.Int32(num),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:  typ.Enum(),
	}
}

func TestGoCrossFileSubtypeRegistersInSubtypeFile(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsP(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field:   []*descriptorpb.FieldDescriptorProto{fieldP("type", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING)},
	}
	fdA, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("pa"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{base},
	}, nil)
	if err != nil {
		t.Fatalf("build A: %v", err)
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{fieldP("v", 1, descriptorpb.FieldDescriptorProto_TYPE_INT32)},
	}
	fdB, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("b.proto"), Package: proto.String("pb"), Syntax: proto.String("proto3"),
		Dependency:  []string{"a.proto"},
		MessageType: []*descriptorpb.DescriptorProto{sub},
	}, probeResolver{map[string]protoreflect.FileDescriptor{"a.proto": fdA}})
	if err != nil {
		t.Fatalf("build B: %v", err)
	}
	all := []protoreflect.FileDescriptor{fdA, fdB}
	gen := gogen.NewGenerator()
	outB, err := gen.Generate(all, fdB, gogen.Options{})
	if err != nil {
		t.Fatalf("gen B: %v", err)
	}
	t.Logf("B:\n%s", outB.Content)
	if !strings.Contains(outB.Content, "BaseSubTypes.Register(") {
		t.Fatalf("cross-file subtype must register in its own file:\n%s", outB.Content)
	}
	if strings.Contains(outB.Content, "var BaseSubTypes") {
		t.Fatalf("subtype file must not redeclare registry var:\n%s", outB.Content)
	}
	outA, err := gen.Generate(all, fdA, gogen.Options{})
	if err != nil {
		t.Fatalf("gen A: %v", err)
	}
	if !strings.Contains(outA.Content, "var BaseSubTypes") {
		t.Fatalf("base file must declare registry var:\n%s", outA.Content)
	}
}

func TestGoOneofCaseSkipsOmittedField(t *testing.T) {
	omitted := true
	oneof := int32(0)
	fa := fieldP("alpha", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING)
	fa.OneofIndex = &oneof
	fo := &descriptorpb.FieldOptions{}
	proto.SetExtension(fo, webpb.E_Opts, &webpb.FieldOpts{Go: &webpb.GoFieldOpts{Omitted: &omitted}})
	fa.Options = fo
	fb := fieldP("beta", 2, descriptorpb.FieldDescriptorProto_TYPE_STRING)
	fb.OneofIndex = &oneof
	msg := &descriptorpb.DescriptorProto{
		Name:      proto.String("M"),
		Field:     []*descriptorpb.FieldDescriptorProto{fa, fb},
		OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("choice")}},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("m.proto"), Package: proto.String("pm"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{msg},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	t.Logf("out:\n%s", out.Content)
	if strings.Contains(out.Content, "m.Alpha") {
		t.Fatalf("oneof Case method must not reference omitted field:\n%s", out.Content)
	}
}

func TestGoDuplicateGoFieldNamesError(t *testing.T) {
	msg := &descriptorpb.DescriptorProto{
		Name: proto.String("M"),
		Field: []*descriptorpb.FieldDescriptorProto{
			fieldP("foo_bar", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING),
			fieldP("fooBar", 2, descriptorpb.FieldDescriptorProto_TYPE_STRING),
		},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("m.proto"), Package: proto.String("pm"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{msg},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err == nil {
		t.Fatalf("foo_bar/fooBar both map to FooBar: generator must error, got:\n%s", out.Content)
	}
}

func TestGoDuplicateExtendsFieldErrors(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:  proto.String("Base"),
		Field: []*descriptorpb.FieldDescriptorProto{fieldP("v", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING)},
	}
	child := &descriptorpb.DescriptorProto{
		Name:    proto.String("Child"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("Base")}),
		Field:   []*descriptorpb.FieldDescriptorProto{fieldP("v", 2, descriptorpb.FieldDescriptorProto_TYPE_STRING)},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("m.proto"), Package: proto.String("pm"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{base, child},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err == nil {
		t.Fatalf("duplicate extends field must error like TS/Java, got:\n%s", out.Content)
	}
}

func TestGoInt64AsStringDefault(t *testing.T) {
	asString := true
	f := fieldP("big", 1, descriptorpb.FieldDescriptorProto_TYPE_INT64)
	f.DefaultValue = proto.String("42")
	fo := &descriptorpb.FieldOptions{}
	proto.SetExtension(fo, webpb.E_Opts, &webpb.FieldOpts{Go: &webpb.GoFieldOpts{AsString: &asString}})
	f.Options = fo
	msg := &descriptorpb.DescriptorProto{
		Name:  proto.String("M"),
		Field: []*descriptorpb.FieldDescriptorProto{f},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("m.proto"), Package: proto.String("pm"), Syntax: proto.String("proto2"),
		MessageType: []*descriptorpb.DescriptorProto{msg},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	t.Logf("out:\n%s", out.Content)
	if !strings.Contains(out.Content, `webpbPtr("42")`) {
		t.Fatalf("int64_as_string default must be quoted:\n%s", out.Content)
	}
}

func TestGoBytesAndInfDefaults(t *testing.T) {
	fb := fieldP("data", 1, descriptorpb.FieldDescriptorProto_TYPE_BYTES)
	fb.DefaultValue = proto.String("hi")
	ff := fieldP("fscore", 2, descriptorpb.FieldDescriptorProto_TYPE_FLOAT)
	ff.DefaultValue = proto.String("inf")
	fn := fieldP("nscore", 3, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE)
	fn.DefaultValue = proto.String("nan")
	msg := &descriptorpb.DescriptorProto{
		Name:  proto.String("M"),
		Field: []*descriptorpb.FieldDescriptorProto{fb, ff, fn},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("m.proto"), Package: proto.String("pm"), Syntax: proto.String("proto2"),
		MessageType: []*descriptorpb.DescriptorProto{msg},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	t.Logf("out:\n%s", out.Content)
	if !strings.Contains(out.Content, "hi") {
		t.Fatalf("bytes default must be emitted:\n%s", out.Content)
	}
	if strings.Contains(out.Content, "+Inf") || !strings.Contains(out.Content, "math.Inf(1)") {
		t.Fatalf("inf default must use math.Inf:\n%s", out.Content)
	}
	if !strings.Contains(out.Content, "math.NaN()") {
		t.Fatalf("nan default must use math.NaN:\n%s", out.Content)
	}
}

// A package merely containing the substring "google.protobuf" (here
// google.protobufish) is a user package, not a well-known type file:
// it must generate output instead of being silently skipped, while the
// real well-known package stays ignored.
func TestGoProtobufishPackageNotIgnored(t *testing.T) {
	m := &descriptorpb.DescriptorProto{Name: proto.String("Thing"), Field: []*descriptorpb.FieldDescriptorProto{msgField("name", 1, "")}}
	p := goFileProto("c.proto", "google.protobufish", "example.com/protish", m)
	fd := goBuildFile(t, p)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, "type Thing struct") {
		t.Fatalf("google.protobufish must generate:\n%s", out.Content)
	}
	p2 := goFileProto("w.proto", "google.protobuf", "example.com/wkt", m)
	fd2 := goBuildFile(t, p2)
	out2, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd2}, fd2, gogen.Options{})
	if err != nil {
		t.Fatalf("wkt gen: %v", err)
	}
	if strings.Contains(out2.Content, "type Thing struct") {
		t.Fatalf("google.protobuf must stay ignored:\n%s", out2.Content)
	}
}
