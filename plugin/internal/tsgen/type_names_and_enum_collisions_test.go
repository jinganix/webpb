package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

type enumCollisionResolver struct {
	byPath map[string]protoreflect.FileDescriptor
}

func (r *enumCollisionResolver) FindFileByPath(p string) (protoreflect.FileDescriptor, error) {
	if fd, ok := r.byPath[p]; ok {
		return fd, nil
	}
	return nil, protoregistry.NotFound
}
func (r *enumCollisionResolver) FindDescriptorByName(n protoreflect.FullName) (protoreflect.Descriptor, error) {
	return nil, protoregistry.NotFound
}

func protodescNewFile(name, pkg string, msgs []*descriptorpb.DescriptorProto, enums []*descriptorpb.EnumDescriptorProto) (protoreflect.FileDescriptor, error) {
	return protodesc.FileOptions{AllowUnresolvable: true}.New(&descriptorpb.FileDescriptorProto{
		Name: proto.String(name), Package: proto.String(pkg), Syntax: proto.String("proto3"),
		MessageType: msgs, EnumType: enums,
	}, &enumCollisionResolver{byPath: map[string]protoreflect.FileDescriptor{}})
}

func tsGen(t *testing.T, fd protoreflect.FileDescriptor, all []protoreflect.FileDescriptor) (string, error) {
	t.Helper()
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		return "", err
	}
	return out.MainTS, nil
}

func TestTsTypeNameWebpbRejected(t *testing.T) {
	msg := &descriptorpb.DescriptorProto{Name: proto.String("Webpb"),
		Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}
	fd := tsFile([]*descriptorpb.DescriptorProto{msg}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGen(t, fd, all)
	if err == nil && strings.Contains(out, "export class Webpb") && strings.Contains(out, `from "webpb"`) {
		t.Fatalf("message Webpb collides with the webpb runtime import:\n%s", out)
	}
	if err == nil {
		t.Fatal("message named Webpb must be rejected")
	}
}

func TestTsPrimitiveTypeNamesRejected(t *testing.T) {
	for _, name := range []string{"string", "any", "unknown", "object", "number", "symbol", "bigint", "undefined", "never"} {
		msg := &descriptorpb.DescriptorProto{Name: proto.String(name),
			Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}
		fd := tsFile([]*descriptorpb.DescriptorProto{msg}, nil)
		all := []protoreflect.FileDescriptor{fd}
		if _, err := tsGen(t, fd, all); err == nil {
			t.Fatalf("TS type name %q is a primitive type name (TS2414) and must be rejected", name)
		}
	}
	// Enum with a primitive name, nested in a message namespace.
	outer := &descriptorpb.DescriptorProto{
		Name:     proto.String("Outer"),
		EnumType: []*descriptorpb.EnumDescriptorProto{tsEnum("any", "A")},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{outer}, nil)
	all := []protoreflect.FileDescriptor{fd}
	if _, err := tsGen(t, fd, all); err == nil {
		t.Fatal("nested enum named any must be rejected like top-level types")
	}
}

func innerMsg() *descriptorpb.DescriptorProto {
	return &descriptorpb.DescriptorProto{Name: proto.String("Inner"),
		Field: []*descriptorpb.FieldDescriptorProto{strField("name", 1, "")}}
}

func TestTsEmptyKeyQueryPlaceholder(t *testing.T) {
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Path: proto.String("/x?={v}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{msg}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGen(t, fd, all)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Contains(out, `"": "={v}"`) {
		t.Fatalf("empty-key placeholder must bind the field, not stay literal:\n%s", out)
	}
	if !strings.Contains(out, `"": this.v`) {
		t.Fatalf("empty-key query must carry the accessor:\n%s", out)
	}
}

func TestTsPathThroughRepeatedRejected(t *testing.T) {
	items := tsStrField("items", 1, ".p.Inner")
	items.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Path: proto.String("/x/{items.name}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{items},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{msg, innerMsg()}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGen(t, fd, all)
	if err == nil {
		t.Fatalf("path accessor traversing repeated field must be rejected, got:\n%s", out)
	}
}

func TestTsPathThroughMapRejected(t *testing.T) {
	entry := &descriptorpb.DescriptorProto{
		Name: proto.String("AttrsEntry"),
		Options: &descriptorpb.MessageOptions{
			MapEntry: proto.Bool(true),
		},
		Field: []*descriptorpb.FieldDescriptorProto{
			strField("key", 1, ""),
			strField("value", 2, ""),
		},
	}
	attrs := tsStrField("attrs", 1, ".p.M.AttrsEntry")
	attrs.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	msg := &descriptorpb.DescriptorProto{
		Name:       proto.String("M"),
		Options:    msgOptsFor(&webpb.OptMessageOpts{Path: proto.String("/x/{attrs.key}")}),
		Field:      []*descriptorpb.FieldDescriptorProto{attrs},
		NestedType: []*descriptorpb.DescriptorProto{entry},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{msg}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGen(t, fd, all)
	if err == nil {
		t.Fatalf("path accessor traversing map field must be rejected, got:\n%s", out)
	}
}

func TestTsPathOmittedFieldRejected(t *testing.T) {
	secret := fieldOpts(strField("secret", 1, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Omitted: proto.Bool(true)}})
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Path: proto.String("/x/{secret}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{secret},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{msg}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGen(t, fd, all)
	if err == nil {
		t.Fatalf("path referencing omitted field must be rejected, got:\n%s", out)
	}
}

func TestTsSameNameEnumsFromTwoPackages(t *testing.T) {
	mkEnumFile := func(fileName, pkg string) protoreflect.FileDescriptor {
		fd, err := protodescNewFile(fileName, pkg, nil, []*descriptorpb.EnumDescriptorProto{tsEnum("Status", "ON", "OFF")})
		if err != nil {
			t.Fatalf("build %s: %v", pkg, err)
		}
		return fd
	}
	fdA := mkEnumFile("a.proto", "pa")
	fdB := mkEnumFile("b.proto", "pb")
	fa := strField("a", 1, ".pa.Status")
	fa.Type = descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum()
	fb := strField("b", 2, ".pb.Status")
	fb.Type = descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum()
	msg := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{fa, fb}}
	fdM, err := protodescNewFile("m.proto", "pc", []*descriptorpb.DescriptorProto{msg}, nil)
	if err != nil {
		t.Fatalf("build main: %v", err)
	}
	all := []protoreflect.FileDescriptor{fdA, fdB, fdM}
	out, err := tsGen(t, fdM, all)
	if err != nil {
		return // rejected is acceptable
	}
	// Both fields cannot be typed with the bare name Status imported from
	// two modules (TS2300); one must be qualified or generation rejected.
	count := strings.Count(out, "import type { Status }")
	if count > 1 {
		t.Fatalf("duplicate bare Status imports from two packages:\n%s", out)
	}
	if strings.Contains(out, "a?: Status") && strings.Contains(out, "b?: Status") {
		t.Fatalf("both fields typed with ambiguous bare Status:\n%s", out)
	}
}

func TestTsLocalEnumCollidesWithImportedEnum(t *testing.T) {
	fdA, err := protodescNewFile("a.proto", "pa", nil, []*descriptorpb.EnumDescriptorProto{tsEnum("Status", "ON", "OFF")})
	if err != nil {
		t.Fatalf("build pa: %v", err)
	}
	fa := strField("a", 1, ".pa.Status")
	fa.Type = descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum()
	msg := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{fa}}
	fdM, err := protodescNewFile("m.proto", "pc",
		[]*descriptorpb.DescriptorProto{msg},
		[]*descriptorpb.EnumDescriptorProto{tsEnum("Status", "X", "Y")})
	if err != nil {
		t.Fatalf("build pc: %v", err)
	}
	all := []protoreflect.FileDescriptor{fdA, fdM}
	out, err := tsGen(t, fdM, all)
	if err != nil {
		return // rejected is acceptable
	}
	if strings.Contains(out, `import type { Status } from "./pa"`) && strings.Contains(out, "enum Status") {
		t.Fatalf("bare imported Status collides with locally declared Status:\n%s", out)
	}
}

func TestTsEnumFallbackAliasAvoidsExistingBindings(t *testing.T) {
	fdA, err := protodescNewFile("a.proto", "pa", nil, []*descriptorpb.EnumDescriptorProto{
		tsEnum("pb", "X"), tsEnum("Status", "ON"),
	})
	if err != nil {
		t.Fatalf("build pa: %v", err)
	}
	fdB, err := protodescNewFile("b.proto", "pb", nil, []*descriptorpb.EnumDescriptorProto{tsEnum("Status", "OFF")})
	if err != nil {
		t.Fatalf("build pb: %v", err)
	}
	mk := func(name string, num int32, typeName string) *descriptorpb.FieldDescriptorProto {
		f := strField(name, num, typeName)
		f.Type = descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum()
		return f
	}
	msg := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{
		mk("p", 1, ".pa.pb"), mk("a", 2, ".pa.Status"), mk("b", 3, ".pb.Status"),
	}}
	fdM, err := protodescNewFile("m.proto", "pc", []*descriptorpb.DescriptorProto{msg}, nil)
	if err != nil {
		t.Fatalf("build pc: %v", err)
	}
	all := []protoreflect.FileDescriptor{fdA, fdB, fdM}
	out, err := tsGen(t, fdM, all)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Contains(out, "import * as pb from") && strings.Contains(out, "pb } from \"./pa\"") {
		// bare type-import named pb exists (from ./pa), so the namespace
		// fallback alias must not also be pb
		t.Fatalf("fallback namespace alias pb collides with bare pb import:\n%s", out)
	}
}

func TestTsEnumNamedWebpbRejected(t *testing.T) {
	fd := tsFile(nil, []*descriptorpb.EnumDescriptorProto{tsEnum("Webpb", "A")})
	all := []protoreflect.FileDescriptor{fd}
	if _, err := tsGen(t, fd, all); err == nil {
		t.Fatal("enum named Webpb must be rejected like message Webpb")
	}
}

func TestTsDuplicateSubValueRejected(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsFor(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("type", 1, "")},
	}
	mkSub := func(name string) *descriptorpb.DescriptorProto {
		return &descriptorpb.DescriptorProto{
			Name:    proto.String(name),
			Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
			Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
		}
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{base, mkSub("SubA"), mkSub("SubB")}, nil)
	all := []protoreflect.FileDescriptor{fd}
	files, err := (&tsgen.FromAliasGenerator{}).Generate(tsgen.NewGeneratorContext(all, all))
	if err == nil {
		t.Fatalf("duplicate sub_value x must be rejected instead of silently overwriting fromAliases, got %v", files)
	}
}
