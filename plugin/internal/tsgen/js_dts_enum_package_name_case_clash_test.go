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

func jsDtsFile(t *testing.T, name, pkg string, enums []*descriptorpb.EnumDescriptorProto, msgs []*descriptorpb.DescriptorProto) protoreflect.FileDescriptor {
	t.Helper()
	fileOpts := &descriptorpb.FileOptions{}
	proto.SetExtension(fileOpts, webpb.E_FOpts, &webpb.FileOpts{
		Ts: &webpb.TsFileOpts{EnumEmitMode: proto.String("js_dts")},
	})
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String(name), Package: proto.String(pkg), Syntax: proto.String("proto3"),
		Options:     fileOpts,
		MessageType: msgs,
		EnumType:    enums,
	}, nil)
	if err != nil {
		t.Fatalf("build %s: %v", name, err)
	}
	return fd
}

// A js_dts enum whose name equals a package name only by case
// (package "kind", enum Kind) emits Kind.d.ts next to kind.ts; on
// case-insensitive filesystems the shim's "./Kind" import resolves
// to the shim itself (TS2303) and TS1261 rejects the pair. Such
// enums must fall back to inline emission, in their own package and
// across packages (package "a" enum B next to package b's b.ts).
func TestTsJsDtsEnumPackageNameCaseClashFallsBackInline(t *testing.T) {
	kind := &descriptorpb.EnumDescriptorProto{
		Name: proto.String("Kind"),
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("KIND_A"), Number: proto.Int32(0)},
		},
	}
	fdKind := jsDtsFile(t, "kind.proto", "kind", []*descriptorpb.EnumDescriptorProto{kind}, nil)
	enumB := &descriptorpb.EnumDescriptorProto{
		Name: proto.String("B"),
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("B_ONE"), Number: proto.Int32(0)},
		},
	}
	fdA := jsDtsFile(t, "a.proto", "a", []*descriptorpb.EnumDescriptorProto{enumB}, nil)
	fdB, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("b.proto"), Package: proto.String("b"), Syntax: proto.String("proto3"),
	}, nil)
	if err != nil {
		t.Fatalf("build b: %v", err)
	}
	all := []protoreflect.FileDescriptor{fdKind, fdA, fdB}
	ctx := tsgen.NewGeneratorContext(all, all)
	for _, fd := range []protoreflect.FileDescriptor{fdKind, fdA} {
		out, err := tsgen.NewGenerator().Generate(ctx, fd)
		if err != nil {
			t.Fatalf("gen %s: %v", fd.Path(), err)
		}
		for name := range out.Extra {
			t.Fatalf("clashing js_dts enum must fall back inline, got split file %s for %s", name, fd.Path())
		}
		if !strings.Contains(out.MainTS, "export enum") {
			t.Fatalf("expected inline enum in %s output:\n%s", fd.Path(), out.MainTS)
		}
	}
}
