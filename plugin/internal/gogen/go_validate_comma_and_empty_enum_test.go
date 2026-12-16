package gogen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/gogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// A comma inside a pattern spliced into a Go validate struct tag splits
// the tag into a truncated regex plus an unknown validator name, which
// panics when the user runs their validator. Reject at codegen when the
// pattern template actually substitutes the value.
func TestGoValidatePatternWithCommaRejected(t *testing.T) {
	f := fieldOpts(msgField("code", 1, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{
		Valid: &webpb.FieldValidation{Pattern: proto.String("^a,b$")},
	}})
	msg := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	p := &descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{msg},
	}
	fo := &descriptorpb.FileOptions{}
	proto.SetExtension(fo, webpb.E_FOpts, &webpb.FileOpts{Go: &webpb.GoFileOpts{
		Validation: &webpb.GoValidationMapping{PatternTemplate: proto.String("regex={{value}}")},
	}})
	p.Options = fo
	fd, err := protodesc.NewFile(p, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
		t.Fatal("pattern containing ',' spliced into a Go validate tag must be rejected at generation")
	}
}

// A lookahead/backreference pattern is valid in Java/JavaScript but
// Go's RE2 engine cannot compile it, so splicing it into a Go validate
// tag makes the validator panic at runtime. Reject it at codegen when
// the pattern template actually substitutes the value; with the
// default (empty) template the pattern is dropped and stays valid.
func TestGoValidatePatternWithRe2UnsupportedFeatureRejected(t *testing.T) {
	build := func(pattern, template string) []protoreflect.FileDescriptor {
		f := fieldOpts(msgField("code", 1, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{
			Valid: &webpb.FieldValidation{Pattern: proto.String(pattern)},
		}})
		msg := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
		p := &descriptorpb.FileDescriptorProto{
			Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
			MessageType: []*descriptorpb.DescriptorProto{msg},
		}
		fo := &descriptorpb.FileOptions{}
		proto.SetExtension(fo, webpb.E_FOpts, &webpb.FileOpts{Go: &webpb.GoFileOpts{
			Validation: &webpb.GoValidationMapping{PatternTemplate: proto.String(template)},
		}})
		p.Options = fo
		fd, err := protodesc.NewFile(p, nil)
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		return []protoreflect.FileDescriptor{fd}
	}
	for _, pattern := range []string{`^(?=.*[A-Z]).+$`, `(a)\1`, `(?<n>a)\k<n>`} {
		fds := build(pattern, "regex={{value}}")
		if _, err := gogen.NewGenerator().Generate(fds, fds[0], gogen.Options{}); err == nil {
			t.Fatalf("pattern %q spliced into a Go validate tag must be rejected at generation", pattern)
		}
	}
	// Default empty template: no tag is emitted, generation succeeds.
	fds := build(`^(?=.*[A-Z]).+$`, "")
	if _, err := gogen.NewGenerator().Generate(fds, fds[0], gogen.Options{}); err != nil {
		t.Fatalf("lookahead pattern without a Go pattern template must generate: %v", err)
	}
	// RE2-compatible pattern still emits its tag.
	fds = build(`^[a-z]+$`, "regex={{value}}")
	out, err := gogen.NewGenerator().Generate(fds, fds[0], gogen.Options{})
	if err != nil {
		t.Fatalf("portable pattern must generate: %v", err)
	}
	if !strings.Contains(out.Content, `validate:"regex=^[a-z]+$"`) {
		t.Fatalf("portable pattern tag missing:\n%s", out.Content)
	}
}

// The package= plugin parameter is a default only (README: overridden by
// go.package/go_package). A well-known type file declares its own
// go_package and is never generated, so flattening it into the caller's
// package= value emitted bare *Timestamp references that do not compile.
func TestGoPackagePluginParamDoesNotOverrideGoPackage(t *testing.T) {
	tsMsg := &descriptorpb.DescriptorProto{Name: proto.String("Timestamp"),
		Field: []*descriptorpb.FieldDescriptorProto{msgField("seconds", 1, "")}}
	fdW := goBuildFile(t, goFileProto("google/protobuf/timestamp.proto", "google.protobuf",
		"google.golang.org/protobuf/types/known/timestamppb;timestamppb", tsMsg))
	api := &descriptorpb.DescriptorProto{Name: proto.String("Api"),
		Field: []*descriptorpb.FieldDescriptorProto{msgField("ts", 1, ".google.protobuf.Timestamp")}}
	protoB := goFileProto("api/api.proto", "api", "example.com/api;api", api)
	protoB.Dependency = []string{"google/protobuf/timestamp.proto"}
	fdB := goBuildFile(t, protoB, fdW)
	opts := gogen.Options{Package: "demo"}
	if got := gogen.NewGenerator().PackageFor(fdB, opts); got != "api" {
		t.Fatalf("go_package must override package= plugin parameter, got package %q", got)
	}
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fdW, fdB}, fdB, opts)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, "timestamppb.Timestamp") ||
		!strings.Contains(out.Content, "google.golang.org/protobuf/types/known/timestamppb") {
		t.Fatalf("well-known field must stay qualified under its own go_package:\n%s", out.Content)
	}
}

func goEnumValueWithWire(name string, num int32, wire string) *descriptorpb.EnumValueDescriptorProto {
	ev := &descriptorpb.EnumValueDescriptorProto{Name: proto.String(name), Number: proto.Int32(num)}
	o := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(o, webpb.E_VOpts, &webpb.EnumValueOpts{Opt: &webpb.OptEnumValueOpts{Value: proto.String(wire)}})
	ev.Options = o
	return ev
}

// The x pattern flag (Java COMMENTS) becomes a leading (?x) group
// in the Go validate-tag value, which RE2 cannot compile: the raw
// pattern passes the RE2 check while the emitted tag panics the
// validator at runtime. Compile the flag-prefixed value and reject
// at generation when a pattern template splices it.
func TestGoValidatePatternWithXFlagRejected(t *testing.T) {
	build := func(flags, template string) []protoreflect.FileDescriptor {
		f := fieldOpts(msgField("code", 1, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{
			Valid: &webpb.FieldValidation{Pattern: proto.String("^a b$"), PatternFlags: proto.String(flags)},
		}})
		msg := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
		p := &descriptorpb.FileDescriptorProto{
			Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
			MessageType: []*descriptorpb.DescriptorProto{msg},
		}
		fo := &descriptorpb.FileOptions{}
		proto.SetExtension(fo, webpb.E_FOpts, &webpb.FileOpts{Go: &webpb.GoFileOpts{
			Validation: &webpb.GoValidationMapping{PatternTemplate: proto.String(template)},
		}})
		p.Options = fo
		fd, err := protodesc.NewFile(p, nil)
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		return []protoreflect.FileDescriptor{fd}
	}
	for _, flags := range []string{"x", "ix", "COMMENTS"} {
		fds := build(flags, "regex={{value}}")
		if _, err := gogen.NewGenerator().Generate(fds, fds[0], gogen.Options{}); err == nil {
			t.Fatalf("pattern_flags %q spliced into a Go validate tag must be rejected at generation", flags)
		}
	}
	// Without a splicing template the pattern is dropped and stays valid.
	fds := build("x", "")
	if _, err := gogen.NewGenerator().Generate(fds, fds[0], gogen.Options{}); err != nil {
		t.Fatalf("x-flag pattern without a Go pattern template must generate: %v", err)
	}
	// RE2-supported flags still emit their tag.
	fds = build("i", "regex={{value}}")
	out, err := gogen.NewGenerator().Generate(fds, fds[0], gogen.Options{})
	if err != nil {
		t.Fatalf("i-flag pattern must generate: %v", err)
	}
	if !strings.Contains(out.Content, "regex=(?i)^a b$") {
		t.Fatalf("i flag must become an inline (?i) group in the tag:\n%s", out.Content)
	}
}

// An explicitly declared empty wire string (value: "") must render as
// "" in Go string enums, not fall back to the member name.
func TestGoExplicitEmptyStringEnumValueKept(t *testing.T) {
	e := &descriptorpb.EnumDescriptorProto{Name: proto.String("Status"), Value: []*descriptorpb.EnumValueDescriptorProto{
		goEnumValueWithWire("STATUS_ON", 0, "on"),
		goEnumValueWithWire("STATUS_OFF", 1, ""),
	}}
	o := &descriptorpb.EnumOptions{}
	proto.SetExtension(o, webpb.E_EOpts, &webpb.EnumOpts{Opt: &webpb.OptEnumOpts{StringValue: proto.Bool(true)}})
	e.Options = o
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		EnumType: []*descriptorpb.EnumDescriptorProto{e},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, `Status_STATUS_OFF Status = ""`) {
		t.Fatalf("explicit empty string enum value must render as \"\":\n%s", out.Content)
	}
	if !strings.Contains(out.Content, `Status_STATUS_ON  Status = "on"`) {
		t.Fatalf("non-empty string enum value must render as \"on\":\n%s", out.Content)
	}
}
