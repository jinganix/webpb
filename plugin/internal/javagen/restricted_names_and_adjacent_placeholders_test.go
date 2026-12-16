package javagen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/javagen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestJavaRestrictedTypeNamesRejected(t *testing.T) {
	// record/yield/var/sealed/permits are legal Java identifiers in
	// field position but cannot be type declaration names (javac:
	// "'record' not allowed here"), so they must be rejected as types.
	for _, name := range []string{"record", "yield", "var", "sealed", "permits"} {
		m := &descriptorpb.DescriptorProto{Name: proto.String(name), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}}
		fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
		if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err == nil {
			t.Fatalf("Java type name %q must be rejected", name)
		}
		fdE := jFileWithEnums(nil, []*descriptorpb.EnumDescriptorProto{jEnum(name, "A")})
		if _, err := javagen.NewGenerator().Generate(fdE, []protoreflect.FileDescriptor{fdE}); err == nil {
			t.Fatalf("Java enum name %q must be rejected", name)
		}
		outer := &descriptorpb.DescriptorProto{Name: proto.String("Outer"), NestedType: []*descriptorpb.DescriptorProto{
			{Name: proto.String(name), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}},
		}}
		fdN := jFileWithEnums([]*descriptorpb.DescriptorProto{outer}, nil)
		if _, err := javagen.NewGenerator().Generate(fdN, []protoreflect.FileDescriptor{fdN}); err == nil {
			t.Fatalf("nested Java type Outer.%s must be rejected", name)
		}
	}
	// The same words are fine as field names (identifier position only).
	m := jMsg("M", jField("record", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil))
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
	if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err != nil {
		t.Fatalf("field named record must stay accepted: %v", err)
	}
}

func TestJavaWellKnownFieldIsOpaque(t *testing.T) {
	// google.protobuf.* types have no webpb-generated Java class, and
	// the runtime has no protobuf-java dependency, so importing
	// com.google.protobuf.Timestamp would not compile for users
	// following the README. Like TS, render WKT fields opaque.
	for _, wkt := range []string{"Timestamp", "Duration", "StringValue", "Struct"} {
		wm := &descriptorpb.DescriptorProto{Name: proto.String(wkt), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}}
		fdW := jFileWithDeps(t, "google/protobuf/w.proto", "google.protobuf", "com.google.protobuf", []*descriptorpb.DescriptorProto{wm}, nil)
		f := jField("w", 1, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".google.protobuf."+wkt, nil)
		m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
		fdM := jFileWithDeps(t, "m.proto", "pm", "com.m", []*descriptorpb.DescriptorProto{m}, nil, fdW)
		out, err := javagen.NewGenerator().Generate(fdM, []protoreflect.FileDescriptor{fdW, fdM})
		if err != nil {
			t.Fatalf("wkt %s: %v", wkt, err)
		}
		content := out["com/m/M.java"]
		if strings.Contains(content, "com.google.protobuf") {
			t.Fatalf("wkt %s must not import protobuf-java:\n%s", wkt, content)
		}
		if !strings.Contains(content, "private Object w;") {
			t.Fatalf("wkt %s field must render opaque Object:\n%s", wkt, content)
		}
	}
}

func TestJavaAnyFieldUsesRuntimeMarker(t *testing.T) {
	// google.protobuf.Any alone keeps its concrete type: the import
	// mapper rewrites it to the runtime marker interface.
	wm := &descriptorpb.DescriptorProto{Name: proto.String("Any"), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}}
	fdW := jFileWithDeps(t, "google/protobuf/any.proto", "google.protobuf", "com.google.protobuf", []*descriptorpb.DescriptorProto{wm}, nil)
	f := jField("w", 1, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".google.protobuf.Any", nil)
	m := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fdM := jFileWithDeps(t, "m.proto", "pm", "com.m", []*descriptorpb.DescriptorProto{m}, nil, fdW)
	out, err := javagen.NewGenerator().Generate(fdM, []protoreflect.FileDescriptor{fdW, fdM})
	if err != nil {
		t.Fatalf("any field: %v", err)
	}
	content := out["com/m/M.java"]
	if !strings.Contains(content, "import io.github.jinganix.webpb.runtime.Any;") || !strings.Contains(content, "private Any w;") {
		t.Fatalf("Any field must use the runtime marker interface:\n%s", content)
	}
}

func TestJavaInvalidMethodRejected(t *testing.T) {
	for _, method := range []string{`GE"T`, "GE T", "BREW"} {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: jMsgOpts(&webpb.OptMessageOpts{Method: proto.String(method), Path: proto.String("/x")}),
			Field:   []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)},
		}
		fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
		if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err == nil {
			t.Fatalf("method %q must be rejected (processor splices RequestMethod.<METHOD>)", method)
		}
	}
	_ = proto.String
}

func TestJavaAdjacentPlaceholdersAccepted(t *testing.T) {
	for _, path := range []string{"/x/{a}.{b}", "/x/{a}{b}"} {
		m := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: jMsgOpts(&webpb.OptMessageOpts{Method: proto.String("GET"), Path: proto.String(path)}),
			Field:   []*descriptorpb.FieldDescriptorProto{jStr8("a", 1), jStr8("b", 2)},
		}
		fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
		out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
		if err != nil {
			t.Fatalf("path %s: %v", path, err)
		}
		if !strings.Contains(out["com/example/p/M.java"], `WEBPB_PATH = "`+path+`"`) {
			t.Fatalf("path %s must be preserved in WEBPB_PATH:\n%s", path, out["com/example/p/M.java"])
		}
	}
}

func TestJavaObjectTypeNameRejected(t *testing.T) {
	// A generated class named Object captures every unqualified Object
	// reference in the package, including opaque well-known-type fields.
	m := &descriptorpb.DescriptorProto{Name: proto.String("Object"), Field: []*descriptorpb.FieldDescriptorProto{jStr8("v", 1)}}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{m}, nil)
	if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err == nil {
		t.Fatal("Java type Object must be rejected (shadows java.lang.Object in the package)")
	}
}
