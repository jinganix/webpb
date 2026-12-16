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

// Two flag-only query segments (?debug&trace) both map to the ""
// key in the generated params object literal. Emitting one object
// entry per segment made the second entry overwrite the first, so
// the TS client sent only ?trace while Go/Java (per-segment
// rendering) sent both. Empty-key entries must merge into a single
// entry whose array value query() expands to one bare segment per
// element.
func TestTsDuplicateFlagQuerySegmentsBothEmitted(t *testing.T) {
	for _, pth := range []string{"/x?debug&trace", "/x?debug&{v}", "/x?{v}&debug"} {
		msg := &descriptorpb.DescriptorProto{
			Name:    proto.String("M"),
			Options: msgOptsFor(&webpb.OptMessageOpts{Path: proto.String(pth)}),
			Field:   []*descriptorpb.FieldDescriptorProto{strField("v", 1, "")},
		}
		fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"), MessageType: []*descriptorpb.DescriptorProto{msg}}, nil)
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		files := []protoreflect.FileDescriptor{fd}
		ctx := tsgen.NewGeneratorContext(files, files)
		out, err := tsgen.NewGenerator().Generate(ctx, fd)
		if err != nil {
			t.Fatalf("generate %q: %v", pth, err)
		}
		if strings.Count(out.MainTS, `"":`) != 1 {
			t.Fatalf("path %q: empty-key entries must merge into one object entry:\n%s", pth, out.MainTS)
		}
		if !strings.Contains(out.MainTS, `"debug"`) || !strings.Contains(out.MainTS, `"trace"`) && strings.Contains(pth, "trace") {
			t.Fatalf("path %q: both flag literals must survive:\n%s", pth, out.MainTS)
		}
	}
}
