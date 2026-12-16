package gogen_test

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/gogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestGoAllUnderscoreFieldRejected(t *testing.T) {
	// A field named "_" exports to the blank identifier and "__" to an
	// unexported field: generated path/oneof code would reference
	// m._ (uncompilable) and the runtime could never populate either.
	for _, name := range []string{"_", "__", "___"} {
		m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{msgField(name, 1, "")}}
		fd := goFile(m)
		if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
			t.Fatalf("Go field name %q must be rejected", name)
		}
	}
	// Leading-underscore names with a letter still export normally.
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{msgField("_a", 1, "")}}
	fd := goFile(m)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("field _a must be accepted: %v", err)
	}
	if !strings.Contains(out.Content, "A string") {
		t.Fatalf("field _a must export as A:\n%s", out.Content)
	}
}

func TestGoBacktickAliasGenerates(t *testing.T) {
	// An alias containing a backtick cannot sit inside a raw struct
	// tag literal; generation must fall back to an interpreted string
	// literal instead of failing go/format with a cryptic error.
	f := msgField("my_field", 1, "")
	fo := &descriptorpb.FieldOptions{}
	proto.SetExtension(fo, webpb.E_Opts, &webpb.FieldOpts{Go: &webpb.GoFieldOpts{Alias: proto.String("a`b")}})
	f.Options = fo
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fd := goFile(m)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("alias with backtick must generate: %v", err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "gen.go", out.Content, 0); err != nil {
		t.Fatalf("generated code must parse: %v\n%s", err, out.Content)
	}
	if !strings.Contains(out.Content, "a`b") {
		t.Fatalf("alias text must survive in the tag:\n%s", out.Content)
	}
}

func TestGoInvalidMethodRejected(t *testing.T) {
	for _, method := range []string{`GE"T`, "GE T", "BREW"} {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: msgOptsP(&webpb.OptMessageOpts{Method: proto.String(method), Path: proto.String("/x")}),
			Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
		}
		fd := goFile(m)
		if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
			t.Fatalf("method %q must be rejected", method)
		}
	}
}

func TestGoInvalidPackageNameRejected(t *testing.T) {
	// go_package and the package= plugin parameter are free-form
	// strings; an invalid name must fail with an actionable message
	// instead of a go/format parse error in generated code.
	for _, gp := range []string{"example.com/p;type", "example.com/p;my-pkg", "example.com/p;2bad", "example.com/p;func", "example.com/p;c.d"} {
		pm := goFileProto("a.proto", "p", gp, &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}})
		fd := goBuildFile(t, pm)
		_, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
		if err == nil || !strings.Contains(err.Error(), "invalid Go package name") {
			t.Fatalf("go_package %q: err=%v, want invalid Go package name", gp, err)
		}
	}
	fd := goFile(&descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}})
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{Package: "type"}); err == nil {
		t.Fatal("Options.Package \"type\" must be rejected")
	}
	pm := goFileProto("a.proto", "p", "example.com/p;my_pkg2", &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}})
	fd2 := goBuildFile(t, pm)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd2}, fd2, gogen.Options{})
	if err != nil {
		t.Fatalf("valid package my_pkg2 rejected: %v", err)
	}
	if !strings.Contains(out.Content, "package my_pkg2") {
		t.Fatalf("expected package my_pkg2:\n%s", out.Content)
	}
}

func TestGoAdjacentPlaceholdersAccepted(t *testing.T) {
	// The path pattern must not greedily swallow a second placeholder
	// in the same segment: {a}.{b} and {a}{b} are two accessors.
	for path, want := range map[string]string{
		"/x/{a}.{b}": "/x/%v.%v",
		"/x/{a}{b}":  "/x/%v%v",
	} {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: msgOptsP(&webpb.OptMessageOpts{Method: proto.String("GET"), Path: proto.String(path)}),
			Field:   []*descriptorpb.FieldDescriptorProto{msgField("a", 1, ""), msgField("b", 2, "")},
		}
		fd := goFile(m)
		out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
		if err != nil {
			t.Fatalf("path %s: %v", path, err)
		}
		if !strings.Contains(out.Content, want) || !strings.Contains(out.Content, "webpb.PathValue(m.A)") || !strings.Contains(out.Content, "webpb.PathValue(m.B)") {
			t.Fatalf("path %s must substitute both placeholders:\n%s", path, out.Content)
		}
	}
}
