package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// A subtype base declared in an imported proto that is not a generation
// target must still get its FromAlias registration file: generating only
// the subtype's file used to fail with "Base type not found".
func TestTsSubtypeBaseInDependencyProto(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsFor(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("type", 1, "")},
	}
	fdBase := tsFileP2(t, "base.proto", "pbase", []*descriptorpb.DescriptorProto{base}, nil)
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsFor(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{tsStrField("v", 1, "")},
	}
	fdSub := tsFileP2(t, "sub.proto", "psub", []*descriptorpb.DescriptorProto{sub}, nil, fdBase)
	all := []protoreflect.FileDescriptor{fdBase, fdSub}
	ctx := tsgen.NewGeneratorContext(all, []protoreflect.FileDescriptor{fdSub})

	fromFiles, err := (&tsgen.FromAliasGenerator{}).Generate(ctx)
	if err != nil {
		t.Fatalf("FromAliasGenerator: %v", err)
	}
	content, ok := fromFiles["BaseFromAlias.ts"]
	if !ok {
		t.Fatalf("expected BaseFromAlias.ts, got %v", fromFiles)
	}
	if !strings.Contains(content, `import * as pbase from "./pbase";`) {
		t.Fatalf("registration must import the dependency package module:\n%s", content)
	}
	if !strings.Contains(content, `pbase.Base.fromAliases["x"] = psub.Sub.fromAlias;`) {
		t.Fatalf("registration must target the dependency base class:\n%s", content)
	}
}
