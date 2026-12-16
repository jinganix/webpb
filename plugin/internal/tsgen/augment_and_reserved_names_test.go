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

func tsStrField(name string, num int32, typeName string) *descriptorpb.FieldDescriptorProto {
	f := &descriptorpb.FieldDescriptorProto{
		Name: proto.String(name), Number: proto.Int32(num),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:  descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
	}
	if typeName != "" {
		f.TypeName = proto.String(typeName)
		f.Type = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
	}
	return f
}

func fieldOpts(f *descriptorpb.FieldDescriptorProto, fo *webpb.FieldOpts) *descriptorpb.FieldDescriptorProto {
	o := &descriptorpb.FieldOptions{}
	proto.SetExtension(o, webpb.E_Opts, fo)
	f.Options = o
	return f
}

func inner() *descriptorpb.DescriptorProto {
	v := fieldOpts(tsStrField("val", 1, ""), &webpb.FieldOpts{Ts: &webpb.TsFieldOpts{Alias: proto.String("v_")}})
	return &descriptorpb.DescriptorProto{
		Name:  proto.String("Inner"),
		Field: []*descriptorpb.FieldDescriptorProto{v},
	}
}

func host() *descriptorpb.DescriptorProto {
	return &descriptorpb.DescriptorProto{
		Name:    proto.String("Host"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Open: proto.Bool(true), FieldReserve: proto.Int32(10)}),
		Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("id", 1, "")},
	}
}

func TestTsAugmentFieldMessageAliasConversion(t *testing.T) {
	aug := &descriptorpb.DescriptorProto{
		Name:    proto.String("Aug"),
		Options: msgOptsFor(&webpb.OptMessageOpts{AugmentOf: proto.String("Host")}),
		Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("inner_msg", 1001, ".p.Inner")},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{host(), inner(), aug},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.MainTS, "p.inner_msg = Inner.fromAlias(p.inner_msg)") {
		t.Fatalf("augment-contributed message field must convert in fromAlias:\n%s", out.MainTS)
	}
}

func TestTsNestedAugmentFieldsMerged(t *testing.T) {
	host := host()
	host.NestedType = []*descriptorpb.DescriptorProto{{
		Name:    proto.String("Aug"),
		Options: msgOptsFor(&webpb.OptMessageOpts{AugmentOf: proto.String("Host")}),
		Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("inner_msg", 1001, ".p.Inner")},
	}}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{host, inner()},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.MainTS, "inner_msg?: IInner") {
		t.Fatalf("nested augment fields must merge into Host:\n%s", out.MainTS)
	}
	if strings.Contains(out.MainTS, "export class Aug") {
		t.Fatalf("nested augment message must not be generated as a class:\n%s", out.MainTS)
	}
}

func TestTsCrossFileExtendsWithoutImportAliases(t *testing.T) {
	baseField := fieldOpts(tsStrField("base_field", 1, ""), &webpb.FieldOpts{Ts: &webpb.TsFieldOpts{Alias: proto.String("bf")}})
	base := &descriptorpb.DescriptorProto{
		Name:  proto.String("Base"),
		Field: []*descriptorpb.FieldDescriptorProto{baseField},
	}
	fdA, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("pa"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{base},
	}, nil)
	if err != nil {
		t.Fatalf("build A: %v", err)
	}
	child := &descriptorpb.DescriptorProto{
		Name:    proto.String("Child"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base")}),
		Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("own", 1, "")},
	}
	fdB, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("b.proto"), Package: proto.String("pb"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{child},
	}, nil)
	if err != nil {
		t.Fatalf("build B: %v", err)
	}
	all := []protoreflect.FileDescriptor{fdA, fdB}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, []protoreflect.FileDescriptor{fdB}), fdB)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.MainTS, `"bf": "base_field"`) {
		t.Fatalf("cross-file extends without import must include parent aliases:\n%s", out.MainTS)
	}
}

func TestTsValidationRejectsBadFlagsAndBounds(t *testing.T) {
	gen := func(valid *webpb.FieldValidation, decorators bool) (string, error) {
		fileOpts := &descriptorpb.FileOptions{}
		proto.SetExtension(fileOpts, webpb.E_FOpts, &webpb.FileOpts{Ts: &webpb.TsFileOpts{ValidationDecorators: proto.Bool(decorators)}})
		f := fieldOpts(tsStrField("a", 1, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Valid: valid}})
		msg := &descriptorpb.DescriptorProto{
			Name:  proto.String("M"),
			Field: []*descriptorpb.FieldDescriptorProto{f},
		}
		fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
			Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
			Options:     fileOpts,
			MessageType: []*descriptorpb.DescriptorProto{msg},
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
	if _, err := gen(&webpb.FieldValidation{Pattern: proto.String("^x$"), PatternFlags: proto.String("q")}, true); err == nil {
		t.Fatal("unknown pattern flag q must be rejected")
	}
	if _, err := gen(&webpb.FieldValidation{Min: proto.String("abc")}, true); err == nil {
		t.Fatal("non-numeric min must be rejected")
	}
	out, err := gen(&webpb.FieldValidation{Pattern: proto.String("^x$"), PatternFlags: proto.String("ii")}, true)
	if err != nil {
		t.Fatalf("duplicate flags should be sanitized, not rejected: %v", err)
	}
	if !strings.Contains(out, "@/^x$/i)") && !strings.Contains(out, "/^x$/i)") {
		t.Fatalf("duplicate flag ii must dedupe to a single i:\n%s", out)
	}
}

func TestTsNestedSubtypeRegistered(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsFor(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("type", 1, "")},
	}
	outer := &descriptorpb.DescriptorProto{
		Name: proto.String("Outer"),
		NestedType: []*descriptorpb.DescriptorProto{{
			Name:    proto.String("Sub"),
			Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
			Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("v", 1, "")},
		}},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{base, outer},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	files, err := (&tsgen.SubTypesGenerator{}).Generate(all, all)
	if err != nil {
		t.Fatalf("gen subtypes: %v", err)
	}
	content, ok := files["BaseTypes.ts"]
	if !ok {
		t.Fatalf("nested subtype must produce BaseTypes.ts, got %v", files)
	}
	if !strings.Contains(content, "Outer.ISub") {
		t.Fatalf("nested subtype union must reference Outer.ISub:\n%s", content)
	}
	if strings.Contains(content, "from \"./p.Outer\"") {
		t.Fatalf("re-export module must be the package file, not the dotted type path:\n%s", content)
	}
}

func TestTsReservedFieldNamesRejected(t *testing.T) {
	for _, name := range []string{"constructor", "webpbMeta", "toWebpbAlias"} {
		msg := &descriptorpb.DescriptorProto{
			Name:  proto.String("M"),
			Field: []*descriptorpb.FieldDescriptorProto{tsStrField(name, 1, "")},
		}
		fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
			Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
			MessageType: []*descriptorpb.DescriptorProto{msg},
		}, nil)
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		all := []protoreflect.FileDescriptor{fd}
		if _, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd); err == nil {
			t.Fatalf("field name %q must be rejected instead of emitting uncompilable TS", name)
		}
	}
}

func TestTsDuplicateAliasRejected(t *testing.T) {
	f1 := fieldOpts(tsStrField("first", 1, ""), &webpb.FieldOpts{Ts: &webpb.TsFieldOpts{Alias: proto.String("b"), AutoAlias: proto.Bool(true)}})
	f2 := fieldOpts(tsStrField("second", 2, ""), &webpb.FieldOpts{Ts: &webpb.TsFieldOpts{AutoAlias: proto.Bool(true)}})
	msg := &descriptorpb.DescriptorProto{
		Name:  proto.String("M"),
		Field: []*descriptorpb.FieldDescriptorProto{f1, f2},
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{msg},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	if _, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd); err == nil {
		t.Fatal("explicit alias colliding with an auto alias must be rejected")
	}
}
