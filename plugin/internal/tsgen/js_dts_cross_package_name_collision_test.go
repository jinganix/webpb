package tsgen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Two packages may each declare an enum named Kind. Their js_dts split
// files cannot both be Kind.d.ts: the plugin used to reject the whole
// request with "duplicate output file Kind.d.ts".
func TestTsJsDtsEnumsWithSameNameInDifferentPackagesGetDistinctFiles(t *testing.T) {
	kind := func() []*descriptorpb.EnumDescriptorProto {
		return []*descriptorpb.EnumDescriptorProto{{
			Name: proto.String("Kind"),
			Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: proto.String("KIND_A"), Number: proto.Int32(0)},
			},
		}}
	}
	fdA := jsDtsFile(t, "a.proto", "pa", kind(), nil)
	fdB := jsDtsFile(t, "b.proto", "pb", kind(), nil)
	all := []protoreflect.FileDescriptor{fdA, fdB}
	ctx := tsgen.NewGeneratorContext(all, all)

	for _, tc := range []struct {
		fd   protoreflect.FileDescriptor
		base string
	}{
		{fdA, "pa.Kind"},
		{fdB, "pb.Kind"},
	} {
		out, err := tsgen.NewGenerator().Generate(ctx, tc.fd)
		if err != nil {
			t.Fatalf("generate %s: %v", tc.fd.Path(), err)
		}
		if _, ok := out.Extra[tc.base+".d.ts"]; !ok {
			t.Fatalf("%s must emit %s.d.ts, got %v", tc.fd.Path(), tc.base, out.Extra)
		}
		if _, ok := out.Extra[tc.base+".js"]; !ok {
			t.Fatalf("%s must emit %s.js, got %v", tc.fd.Path(), tc.base, out.Extra)
		}
		if !strings.Contains(out.MainTS, `from "./`+tc.base+`"`) {
			t.Fatalf("%s shim must type-import ./%s:\n%s", tc.fd.Path(), tc.base, out.MainTS)
		}
		if !strings.Contains(out.MainTS, `from "./`+tc.base+`.js"`) {
			t.Fatalf("%s shim must value-import ./%s.js:\n%s", tc.fd.Path(), tc.base, out.MainTS)
		}
	}
}

// A unique enum name keeps the historical {Enum}.d.ts/.js filenames.
func TestTsJsDtsEnumWithUniqueNameKeepsSimpleSplitFile(t *testing.T) {
	fd := jsDtsFile(t, "only.proto", "only", []*descriptorpb.EnumDescriptorProto{{
		Name: proto.String("Solo"),
		Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("SOLO_A"), Number: proto.Int32(0)},
		},
	}}, nil)
	all := []protoreflect.FileDescriptor{fd}
	ctx := tsgen.NewGeneratorContext(all, all)
	out, err := tsgen.NewGenerator().Generate(ctx, fd)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if _, ok := out.Extra["Solo.d.ts"]; !ok {
		t.Fatalf("expected Solo.d.ts, got %v", out.Extra)
	}
	if !strings.Contains(out.MainTS, `from "./Solo"`) {
		t.Fatalf("shim must import ./Solo:\n%s", out.MainTS)
	}
}
