package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func protodescNewFileWithOptions(name string, enums []*descriptorpb.EnumDescriptorProto, fo *descriptorpb.FileOptions) (protoreflect.FileDescriptor, error) {
	return protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String(name), Package: proto.String("p"), Syntax: proto.String("proto3"),
		EnumType: enums, Options: fo,
	}, nil)
}

func allowAliasFile(t *testing.T, enum *descriptorpb.EnumDescriptorProto) protoreflect.FileDescriptor {
	t.Helper()
	enum.Options.AllowAlias = proto.Bool(true)
	fd, err := protodesc.FileOptions{AllowUnresolvable: true}.New(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"),
		EnumType: []*descriptorpb.EnumDescriptorProto{enum},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return fd
}

func TestTsPathAndContextEscapes(t *testing.T) {
	for _, tc := range []struct{ name, path, ctx string }{
		{"quote", "/x\"y/{v}", ""},
		{"backslash", "/x\\z/{v}", ""},
		{"backtick", "/x`y/{v}", ""},
		{"dollarbrace", "/x${y}/{v}", ""},
		{"ctxquote", "/x/{v}", "a\"b"},
		{"ctxbackslash", "/x/{v}", "a\\b"},
	} {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: msgOptsFor(&webpb.OptMessageOpts{Path: proto.String(tc.path), Context: proto.String(tc.ctx)}),
			Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
		}
		fd := tsFile([]*descriptorpb.DescriptorProto{m}, nil)
		all := []protoreflect.FileDescriptor{fd}
		out, err := tsGenerate(t, fd, all)
		if err != nil {
			t.Logf("%s: rejected: %v", tc.name, err)
			continue
		}
		t.Logf("%s generated:\n%s", tc.name, out)
		if tc.name == "quote" && !strings.Contains(out, `\"y`) {
			t.Fatalf("quote in path must be escaped:\n%s", out)
		}
		if tc.name == "backslash" && !strings.Contains(out, `\\z`) {
			t.Fatalf("backslash in path must be escaped:\n%s", out)
		}
		if tc.name == "backtick" && !strings.Contains(out, "\\`y") {
			t.Fatalf("backtick in template path must be escaped:\n%s", out)
		}
	}
}

func TestTsStringDefaultEscapes(t *testing.T) {
	f := strField("s", 1, "")
	f.DefaultValue = proto.String("a\"b\\c\nd\te")
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{m}, nil)
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	t.Logf("default output:\n%s", out)
	if strings.Contains(out, "a\"b") && !strings.Contains(out, `a\"b`) {
		t.Fatalf("string default quote must be escaped:\n%s", out)
	}
}

func TestTsGroupField(t *testing.T) {
	grp := &descriptorpb.DescriptorProto{Name: proto.String("MyGroup"), Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}
	gf := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("mygroup"), Number: proto.Int32(1),
		Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_GROUP.Enum(),
		TypeName: proto.String(".p.M.MyGroup"),
	}
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{gf}, NestedType: []*descriptorpb.DescriptorProto{grp}}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{m}, nil)
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("group field must generate: %v", err)
	}
	if !strings.Contains(out, "M.MyGroup.create") {
		t.Fatalf("group field must convert via nested create:\n%s", out)
	}
}

func TestTsInvalidEnumEmitModeRejected(t *testing.T) {
	for _, mode := range []string{"bogus", "JS_DTS", "js-dts", "javascript"} {
		enum := tsEnum("Foo", "A", "B")
		o := &descriptorpb.EnumOptions{}
		proto.SetExtension(o, webpb.E_EOpts, &webpb.EnumOpts{Ts: &webpb.TsEnumOpts{EnumEmitMode: proto.String(mode)}})
		enum.Options = o
		fd := tsFile(nil, []*descriptorpb.EnumDescriptorProto{enum})
		out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
		if err == nil {
			t.Fatalf("enum_emit_mode %q must be rejected, got inline output:\n%s", mode, out)
		}
	}
	// File-level invalid mode must also be rejected.
	enum := tsEnum("Foo", "A")
	o := &descriptorpb.FileOptions{}
	proto.SetExtension(o, webpb.E_FOpts, &webpb.FileOpts{Ts: &webpb.TsFileOpts{EnumEmitMode: proto.String("bogus")}})
	fd, err := protodescNewFileWithOptions("a.proto", []*descriptorpb.EnumDescriptorProto{enum}, o)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd}); err == nil {
		t.Fatal("file-level enum_emit_mode bogus must be rejected")
	}
}

func TestTsAllowAliasByValueNoDuplicateKeys(t *testing.T) {
	enum := &descriptorpb.EnumDescriptorProto{Name: proto.String("E"), Options: func() *descriptorpb.EnumOptions {
		o := &descriptorpb.EnumOptions{}
		proto.SetExtension(o, webpb.E_EOpts, &webpb.EnumOpts{Ts: &webpb.TsEnumOpts{EnumByValue: proto.Bool(true), EnumByName: proto.Bool(true)}})
		return o
	}(), Value: []*descriptorpb.EnumValueDescriptorProto{
		{Name: proto.String("A"), Number: proto.Int32(0)},
		{Name: proto.String("B"), Number: proto.Int32(0)},
		{Name: proto.String("C"), Number: proto.Int32(1)},
	}}
	fd := allowAliasFile(t, enum)
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if strings.Count(out, "0:") > 1 {
		t.Fatalf("allow_alias ByValue duplicate key 0:\n%s", out)
	}
}

func TestTsStringValueLiteralEscaped(t *testing.T) {
	enum := stringEnum("Status", "ON", "OFF")
	vo := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(vo, webpb.E_VOpts, &webpb.EnumValueOpts{Opt: &webpb.OptEnumValueOpts{Value: proto.String("o\"n\\x")}})
	enum.Value[0].Options = vo
	fd := tsFile(nil, []*descriptorpb.EnumDescriptorProto{enum})
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	t.Logf("string enum output:\n%s", out)
	if strings.Contains(out, `"o"n`) {
		t.Fatalf("string_value literal emitted unescaped:\n%s", out)
	}
}

func TestTsSubValueEscaped(t *testing.T) {
	for _, sv := range []string{`a"b`, `a\b`, "a`b", `a${b}`} {
		base := &descriptorpb.DescriptorProto{
			Name:    proto.String("Base"),
			Options: msgOptsFor(&webpb.OptMessageOpts{SubType: proto.String("type")}),
			Field:   []*descriptorpb.FieldDescriptorProto{strField("type", 1, "")},
		}
		sub := &descriptorpb.DescriptorProto{
			Name:    proto.String("Sub"),
			Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{sv}}),
			Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
		}
		fd := tsFile([]*descriptorpb.DescriptorProto{base, sub}, nil)
		out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
		if err != nil {
			t.Logf("sub_value %q rejected: %v", sv, err)
			continue
		}
		t.Logf("sub_value %q output:\n%s", sv, out)
		if strings.Contains(out, `<"`+sv+`">`) && strings.Contains(sv, "\"") {
			t.Fatalf("sub_value %q emitted unescaped", sv)
		}
	}
}

func TestTsValidationPatternEscaped(t *testing.T) {
	f := fieldOpts(strField("code", 1, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Valid: &webpb.FieldValidation{Pattern: proto.String("a\"b\\\\c")}}})
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fo := &descriptorpb.FileOptions{}
	proto.SetExtension(fo, webpb.E_FOpts, &webpb.FileOpts{Ts: &webpb.TsFileOpts{ValidationObject: proto.Bool(true)}})
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{m}, Options: fo,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	t.Logf("validation output:\n%s", out)
	if strings.Contains(out, `"a"b`) {
		t.Fatalf("pattern emitted unescaped:\n%s", out)
	}
}

func TestTsLiteralQuerySlashPreserved(t *testing.T) {
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Path: proto.String("/x?format=text/plain")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
	}
	fd := tsFile([]*descriptorpb.DescriptorProto{m}, nil)
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, `"format": "text/plain"`) {
		t.Fatalf("literal query slash must stay one query entry:\n%s", out)
	}
}

func TestTsNoPackageTargetNotSilentlySkipped(t *testing.T) {
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("no-package target must generate: %v", err)
	}
	if !strings.Contains(out, "export class M") {
		t.Fatalf("no-package target must emit its types:\n%s", out)
	}
}

func TestTsNoPackageDependencyReference(t *testing.T) {
	dep, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("dep.proto"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Dep"), Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{tsStrField("d", 1, ".Dep")}}
	fd, err := protodesc.FileOptions{AllowUnresolvable: true}.New(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{m}, Dependency: []string{"dep.proto"},
	}, &tsResolver{byPath: map[string]protoreflect.FileDescriptor{"dep.proto": dep}})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{dep, fd})
	if err != nil {
		t.Fatalf("reference to no-package Dep must generate with an import: %v", err)
	}
	if !strings.Contains(out, `from "./dep"`) && !strings.Contains(out, `from "./dep")`) {
		t.Fatalf("reference to no-package Dep must import its derived module:\n%s", out)
	}
}

func TestTsExtendsNoPackageBase(t *testing.T) {
	dep, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("dep.proto"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Dep"), Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Dep")}),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("w", 1, "")},
	}
	fd, err := protodesc.FileOptions{AllowUnresolvable: true}.New(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{m}, Dependency: []string{"dep.proto"},
	}, &tsResolver{byPath: map[string]protoreflect.FileDescriptor{"dep.proto": dep}})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{dep, fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	t.Logf("extends no-package output:\n%s", out)
	if !strings.Contains(out, `from "./dep"`) {
		t.Fatalf("extends of no-package base must import derived module:\n%s", out)
	}
}

func TestTsBytesDefaultNonUtf8(t *testing.T) {
	f := strField("b", 1, "")
	f.Type = descriptorpb.FieldDescriptorProto_TYPE_BYTES.Enum()
	f.DefaultValue = proto.String("\\000\\377\\376abc")
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fd := tsFileP2(t, "a.proto", "p", []*descriptorpb.DescriptorProto{m}, nil)
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, "new Uint8Array([0, 255, 254, 97, 98, 99])") {
		t.Fatalf("bytes default must render raw byte values:\n%s", out)
	}
}

func TestTsMessageAndIMCollision(t *testing.T) {
	m1 := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}
	m2 := &descriptorpb.DescriptorProto{Name: proto.String("IM"), Field: []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")}}
	fd := tsFile([]*descriptorpb.DescriptorProto{m1, m2}, nil)
	out, err := tsGenerate(t, fd, []protoreflect.FileDescriptor{fd})
	t.Logf("IM collision err=%v out=%s", err, out)
	if err == nil && strings.Count(out, "interface IM") >= 1 && strings.Contains(out, "class IM") {
		t.Fatalf("IM interface vs IM class duplicate identifier must be rejected:\n%s", out)
	}
}
