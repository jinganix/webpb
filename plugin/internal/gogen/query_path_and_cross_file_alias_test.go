package gogen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/gogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestGoQueryOnlyLeadingSlashPathGenerates(t *testing.T) {
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsP(&webpb.OptMessageOpts{Path: proto.String("/a={v}&b=text/plain")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	fd := goFile(m)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, `webpb.QuerySegment("a", m.V)`) || !strings.Contains(out.Content, `"b=text/plain"`) {
		t.Fatalf("query-only path with literal slash must render correctly:\\n%s", out.Content)
	}
}

func TestGoCrossFileFromAliasAnyCollision(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsP(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("type", 1, "")},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	fd1 := goBuildFile(t, goFileProto("a.proto", "p", "example.com/p;p", base, sub))
	other := &descriptorpb.DescriptorProto{Name: proto.String("BaseFromAliasAny"), Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
	fd2 := goBuildFile(t, goFileProto("b.proto", "p", "example.com/p;p", other))
	if err := gogen.NewGenerator().CheckPackageCollisions([]protoreflect.FileDescriptor{fd1, fd2}, gogen.Options{}); err == nil {
		t.Fatal("cross-file BaseFromAliasAny collision in same Go package must be rejected")
	}
}

func TestGoEmbeddedPlaceholderWithSlashRejected(t *testing.T) {
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsP(&webpb.OptMessageOpts{Path: proto.String("/x?a={v}/b")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	fd := goFile(m)
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
		t.Fatal("query placeholder followed by /literal must be rejected")
	}
}
