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

func tsGenerate(t *testing.T, fd protoreflect.FileDescriptor, all []protoreflect.FileDescriptor) (string, error) {
	t.Helper()
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		return "", err
	}
	return out.MainTS, nil
}

func tsFile(msgs []*descriptorpb.DescriptorProto, enums []*descriptorpb.EnumDescriptorProto) protoreflect.FileDescriptor {
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: msgs, EnumType: enums,
	}, nil)
	if err != nil {
		panic(err)
	}
	return fd
}

func tsEnum(name string, values ...string) *descriptorpb.EnumDescriptorProto {
	e := &descriptorpb.EnumDescriptorProto{Name: proto.String(name)}
	for i, v := range values {
		e.Value = append(e.Value, &descriptorpb.EnumValueDescriptorProto{
			Name: proto.String(v), Number: proto.Int32(int32(i)),
		})
	}
	return e
}

func TestTsExplicitAliasEscapedInGeneratedCode(t *testing.T) {
	f := fieldOpts(strField("my_field", 1, ""), &webpb.FieldOpts{Ts: &webpb.TsFieldOpts{Alias: proto.String(`a"b`)}})
	msg := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fd := tsFile([]*descriptorpb.DescriptorProto{msg}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGenerate(t, fd, all)
	if err != nil {
		return // rejected is acceptable
	}
	if strings.Contains(out, `"a"b"`) {
		t.Fatalf("explicit alias with quote emitted unescaped:\n%s", out)
	}
	if !strings.Contains(out, `a\"b`) {
		t.Fatalf("explicit alias with quote must be escaped in string literals:\n%s", out)
	}
}

func TestTsSubtypeAliasNonIdentifierUsesBracketAccess(t *testing.T) {
	kindF := fieldOpts(strField("kind", 1, ""), &webpb.FieldOpts{Ts: &webpb.TsFieldOpts{Alias: proto.String("sub-type")}})
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsFor(&webpb.OptMessageOpts{SubType: proto.String("kind")}),
		Field:   []*descriptorpb.FieldDescriptorProto{kindF},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{base, sub}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGenerate(t, fd, all)
	if err != nil {
		return
	}
	if strings.Contains(out, "?.sub-type") {
		t.Fatalf("subtype discriminator alias emitted as dot access, parses as subtraction:\n%s", out)
	}
}

func tsEnumConst(name string, values ...string) *descriptorpb.EnumDescriptorProto {
	e := tsEnum(name, values...)
	o := &descriptorpb.EnumOptions{}
	proto.SetExtension(o, webpb.E_EOpts, &webpb.EnumOpts{Ts: &webpb.TsEnumOpts{DefaultConstEnum: proto.Bool(true)}})
	e.Options = o
	return e
}

func TestTsEnumDerivedNameCollisionsRejected(t *testing.T) {
	cases := []struct {
		name  string
		msgs  []*descriptorpb.DescriptorProto
		enums []*descriptorpb.EnumDescriptorProto
	}{
		{"alias enum", nil, []*descriptorpb.EnumDescriptorProto{tsEnumConst("Foo", "A"), tsEnum("EnumFoo", "B")}},
		{"values vs message", []*descriptorpb.DescriptorProto{{Name: proto.String("FooValues"), Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}},
			[]*descriptorpb.EnumDescriptorProto{tsEnum("Foo", "A")}},
		{"values vs enum", nil, []*descriptorpb.EnumDescriptorProto{tsEnum("Foo", "A"), tsEnum("FooValues", "B")}},
	}
	for _, tc := range cases {
		fd := tsFile(tc.msgs, tc.enums)
		all := []protoreflect.FileDescriptor{fd}
		if _, err := tsGenerate(t, fd, all); err == nil {
			t.Fatalf("%s: derived TS name collision must be rejected", tc.name)
		}
	}
}

func TestTsNestedSubtypeReexportValid(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsFor(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("type", 1, "")},
	}
	outer := &descriptorpb.DescriptorProto{
		Name: proto.String("Outer"),
		NestedType: []*descriptorpb.DescriptorProto{{
			Name:    proto.String("Sub"),
			Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
			Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
		}},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{base, outer}, nil)
	all := []protoreflect.FileDescriptor{fd}
	files, err := (&tsgen.SubTypesGenerator{}).Generate(all, all)
	if err != nil {
		return
	}
	content := files["BaseTypes.ts"]
	if strings.Contains(content, `export type { ISub } from "./p";`) {
		t.Fatalf("nested subtype re-export imports ISub from package file that only exports namespace Outer:\n%s", content)
	}
}

func TestTsSubtypeFilesCollideSameSimpleBaseName(t *testing.T) {
	mk := func(fileName, pkg string) protoreflect.FileDescriptor {
		base := &descriptorpb.DescriptorProto{
			Name:    proto.String("Base"),
			Options: msgOptsFor(&webpb.OptMessageOpts{SubType: proto.String("type")}),
			Field:   []*descriptorpb.FieldDescriptorProto{strField("type", 1, "")},
		}
		sub := &descriptorpb.DescriptorProto{
			Name:    proto.String("Sub"),
			Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
			Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
		}
		fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
			Name: proto.String(fileName), Package: proto.String(pkg), Syntax: proto.String("proto3"),
			MessageType: []*descriptorpb.DescriptorProto{base, sub},
		}, nil)
		if err != nil {
			panic(err)
		}
		return fd
	}
	fdA := mk("a.proto", "pa")
	fdB := mk("b.proto", "pb")
	all := []protoreflect.FileDescriptor{fdA, fdB}
	files, err := (&tsgen.SubTypesGenerator{}).Generate(all, all)
	if err != nil {
		return // rejected acceptable
	}
	if len(files) != 2 {
		t.Fatalf("two bases named Base in different packages must not collapse to one Types file, got %v", files)
	}
	files2, err := (&tsgen.FromAliasGenerator{}).Generate(tsgen.NewGeneratorContext(all, all))
	if err != nil {
		return
	}
	if len(files2) != 2 {
		t.Fatalf("two bases named Base in different packages must not collapse to one FromAlias file, got %v", files2)
	}
}

func TestTsNestedTargetDuplicateFieldsRejected(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{
		Name:    proto.String("Inner"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Open: proto.Bool(true), FieldReserve: proto.Int32(10)}),
		Field: []*descriptorpb.FieldDescriptorProto{
			fieldOpts(strField("x", 1, ""), &webpb.FieldOpts{Ts: &webpb.TsFieldOpts{Alias: proto.String("x1")}}),
		},
	}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{inner}}
	aug := &descriptorpb.DescriptorProto{
		Name:    proto.String("Aug"),
		Options: msgOptsFor(&webpb.OptMessageOpts{AugmentOf: proto.String("Outer.Inner")}),
		Field: []*descriptorpb.FieldDescriptorProto{
			fieldOpts(strField("x", 1001, ""), &webpb.FieldOpts{Ts: &webpb.TsFieldOpts{Alias: proto.String("x2")}}),
		},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{outer, aug}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGenerate(t, fd, all)
	if err != nil {
		return
	}
	if strings.Count(out, "x?:") >= 2 || strings.Count(out, "x?: string") >= 1 && strings.Count(out, "  x") >= 2 {
		t.Fatalf("nested augment duplicate field x emitted twice:\n%s", out)
	}
	if strings.Count(out, "x1") >= 1 && strings.Count(out, "x2") >= 1 && strings.Count(out, "x?:") >= 2 {
		t.Fatalf("nested augment duplicate field x emitted twice:\n%s", out)
	}
	// strongest: interface+class each declare x twice (4 occurrences of "x?")
	if strings.Count(out, "x?") >= 4 {
		t.Fatalf("nested augment duplicate field x emitted twice:\n%s", out)
	}
}

func TestTsNestedInvalidAliasReserveRejected(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{
		Name:    proto.String("Inner"),
		Options: msgOptsFor(&webpb.OptMessageOpts{AliasReserve: proto.Int32(1)}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("x", 5, "")},
	}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{inner}}
	fd := tsFile([]*descriptorpb.DescriptorProto{outer}, nil)
	all := []protoreflect.FileDescriptor{fd}
	if _, err := tsGenerate(t, fd, all); err == nil {
		t.Fatal("nested message with alias_reserve <= max field number must be rejected like top-level")
	}
}

func TestTsUnsafeFieldAndAliasNamesRejected(t *testing.T) {
	for _, name := range []string{"__proto__", "prototype"} {
		msg := &descriptorpb.DescriptorProto{Name: proto.String("M"),
			Field: []*descriptorpb.FieldDescriptorProto{strField(name, 1, "")}}
		fd := tsFile([]*descriptorpb.DescriptorProto{msg}, nil)
		all := []protoreflect.FileDescriptor{fd}
		if _, err := tsGenerate(t, fd, all); err == nil {
			t.Fatalf("field %s is dropped by TS runtime assign/toAlias (unsafe key) and must be rejected at generation", name)
		}
	}
	for _, alias := range []string{"__proto__", "constructor", "prototype"} {
		f := fieldOpts(strField("my_field", 1, ""), &webpb.FieldOpts{Ts: &webpb.TsFieldOpts{Alias: proto.String(alias)}})
		msg := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
		fd := tsFile([]*descriptorpb.DescriptorProto{msg}, nil)
		all := []protoreflect.FileDescriptor{fd}
		if _, err := tsGenerate(t, fd, all); err == nil {
			t.Fatalf("alias %s is dropped by TS runtime toAlias (unsafe key) and must be rejected at generation", alias)
		}
	}
}

func TestTsNestedAugmentInHolderDuplicateRejected(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{
		Name:    proto.String("Inner"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Open: proto.Bool(true), FieldReserve: proto.Int32(10)}),
		Field: []*descriptorpb.FieldDescriptorProto{
			fieldOpts(strField("x", 1, ""), &webpb.FieldOpts{Ts: &webpb.TsFieldOpts{Alias: proto.String("x1")}}),
		},
	}
	outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{inner}}
	holder := &descriptorpb.DescriptorProto{
		Name: proto.String("Holder"),
		NestedType: []*descriptorpb.DescriptorProto{{
			Name:    proto.String("Aug"),
			Options: msgOptsFor(&webpb.OptMessageOpts{AugmentOf: proto.String("Outer.Inner")}),
			Field: []*descriptorpb.FieldDescriptorProto{
				fieldOpts(strField("x", 1001, ""), &webpb.FieldOpts{Ts: &webpb.TsFieldOpts{Alias: proto.String("x2")}}),
			},
		}},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{outer, holder}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGenerate(t, fd, all)
	if err != nil {
		return // rejected acceptable
	}
	if strings.Count(out, "x?:") >= 4 {
		t.Fatalf("nested-in-holder augment duplicate field x emitted twice:\n%s", out)
	}
	t.Fatalf("expected rejection or no duplicate, out:\n%s", out)
}

func TestTsProtoQueryKeyRejected(t *testing.T) {
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Path: proto.String("/x?__proto__={v}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{msg}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGenerate(t, fd, all)
	if err == nil && strings.Contains(out, `"__proto__"`) {
		t.Fatalf("TS query object literal __proto__ key sets prototype instead of emitting the param:\n%s", out)
	}
}

func TestTsEnumValueProtoRejected(t *testing.T) {
	fd := tsFile(nil, []*descriptorpb.EnumDescriptorProto{tsEnum("E", "__proto__", "A")})
	all := []protoreflect.FileDescriptor{fd}
	if _, err := tsGenerate(t, fd, all); err == nil {
		t.Fatal("TS enum value __proto__ corrupts enum/ByName object and must be rejected")
	}
}

func TestTsJsDtsEnumNamedSameAsPackageShim(t *testing.T) {
	enum := tsEnum("Foo", "A")
	o := &descriptorpb.EnumOptions{}
	proto.SetExtension(o, webpb.E_EOpts, &webpb.EnumOpts{Ts: &webpb.TsEnumOpts{EnumEmitMode: proto.String("js_dts")}})
	enum.Options = o
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("Foo"), Syntax: proto.String("proto3"),
		EnumType: []*descriptorpb.EnumDescriptorProto{enum},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsgen.NewGenerator().Generate(tsgen.NewGeneratorContext(all, all), fd)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	t.Logf("main:\n%s\nextra: %v", out.MainTS, out.Extra)
	if strings.Contains(out.MainTS, `from "./Foo"`) {
		t.Fatalf("shim in Foo.ts re-exports type from ./Foo (itself) instead of the Foo.d.ts split file:\n%s", out.MainTS)
	}
}

func TestTsNestedEnumDerivedCollisionInNamespace(t *testing.T) {
	outer := &descriptorpb.DescriptorProto{
		Name: proto.String("Outer"),
		EnumType: []*descriptorpb.EnumDescriptorProto{{
			Name: proto.String("Kind"),
			Options: func() *descriptorpb.EnumOptions {
				o := &descriptorpb.EnumOptions{}
				proto.SetExtension(o, webpb.E_EOpts, &webpb.EnumOpts{Ts: &webpb.TsEnumOpts{DefaultConstEnum: proto.Bool(true)}})
				return o
			}(),
			Value: []*descriptorpb.EnumValueDescriptorProto{{Name: proto.String("A"), Number: proto.Int32(0)}},
		}},
		NestedType: []*descriptorpb.DescriptorProto{{
			Name:  proto.String("EnumKind"),
			Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
		}},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{outer}, nil)
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGenerate(t, fd, all)
	if err == nil && strings.Count(out, "EnumKind") >= 2 && strings.Contains(out, "class EnumKind") && strings.Contains(out, "enum EnumKind") {
		t.Fatalf("nested enum alias EnumKind collides with nested message EnumKind in namespace Outer:\n%s", out)
	}
	if err == nil && strings.Contains(out, "export class EnumKind") && strings.Contains(out, "enum EnumKind") {
		t.Fatalf("nested enum alias EnumKind collides with nested message EnumKind in namespace Outer:\n%s", out)
	}
}
