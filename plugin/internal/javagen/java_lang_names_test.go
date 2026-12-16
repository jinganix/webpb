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

// java.lang types never need an import, so annotations and interfaces
// referencing them by simple name (@Deprecated, implements Comparable)
// must generate without an (f_opts).java.import entry.
func TestJavaBuiltinJavaLangNamesNeedNoImport(t *testing.T) {
	field := jField("old", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", &webpb.FieldOpts{
		Java: &webpb.JavaFieldOpts{Annotation: []string{"@Deprecated", "@Deprecated(since = \"1.0\")"}},
	})
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Implements: []string{"Comparable"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{field},
	}
	fd := jFile("a.proto", "p", "com.example.p", msg)
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("java.lang names must not require an import: %v", err)
	}
	content := out["com/example/p/M.java"]
	if !strings.Contains(content, "@Deprecated") {
		t.Fatalf("expected @Deprecated in output:\n%s", content)
	}
	if strings.Contains(content, "import java.lang.Deprecated") || strings.Contains(content, "import java.lang.Comparable") {
		t.Fatalf("java.lang types must not be imported:\n%s", content)
	}
	if !strings.Contains(content, "Comparable") {
		t.Fatalf("expected Comparable in implements:\n%s", content)
	}
}
