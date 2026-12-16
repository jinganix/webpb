package tsgen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/tsgen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Two proto files of one TypeScript package merge into one module. Packages
// "a.b" and "a_b" both sanitize to the alias a_b, so binding both imports
// under that name emitted a TS2300 duplicate identifier. The generator now
// assigns request-wide unique aliases.
func TestMergedPackageFilesUseDistinctNamespaceAliases(t *testing.T) {
	dep1 := tsFileP2(t, "dep1.proto", "a.b", []*descriptorpb.DescriptorProto{
		{Name: proto.String("M1")},
	}, nil)
	dep2 := tsFileP2(t, "dep2.proto", "a_b", []*descriptorpb.DescriptorProto{
		{Name: proto.String("M2")},
	}, nil)
	f1Field := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("x"), Number: proto.Int32(1),
		Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".a.b.M1"),
	}
	f2Field := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("y"), Number: proto.Int32(1),
		Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".a_b.M2"),
	}
	fd1 := tsFileP2(t, "one.proto", "shared", []*descriptorpb.DescriptorProto{
		{Name: proto.String("User1"), Field: []*descriptorpb.FieldDescriptorProto{f1Field}},
	}, nil, dep1, dep2)
	fd2 := tsFileP2(t, "two.proto", "shared", []*descriptorpb.DescriptorProto{
		{Name: proto.String("User2"), Field: []*descriptorpb.FieldDescriptorProto{f2Field}},
	}, nil, dep1, dep2)
	merged := mergeGeneratedPackages(t, []protoreflect.FileDescriptor{dep1, dep2, fd1, fd2}, fd1, fd2)
	for _, want := range []string{
		`import * as a_b_1 from "./a.b";`,
		`import * as a_b_2 from "./a_b";`,
		"x?: a_b_1.IM1 | null;",
		"y?: a_b_2.IM2 | null;",
	} {
		if !strings.Contains(merged, want) {
			t.Fatalf("merged file missing %q:\n%s", want, merged)
		}
	}
	if strings.Contains(merged, `import * as a_b from`) {
		t.Fatalf("duplicate a_b binding in merged file:\n%s", merged)
	}
}

// Bare enum type imports from two packages with the same enum name also
// duplicated a binding when their files merged into one module. They are
// namespace-qualified through the unique package aliases instead.
func TestMergedPackageFilesQualifyAmbiguousEnumImports(t *testing.T) {
	e1 := tsEnum("Status", "A", "B")
	e2 := tsEnum("Status", "C", "D")
	dep1 := tsFileP2(t, "enumdep1.proto", "p.one", nil, []*descriptorpb.EnumDescriptorProto{e1})
	dep2 := tsFileP2(t, "enumdep2.proto", "p.two", nil, []*descriptorpb.EnumDescriptorProto{e2})
	f1Field := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("x"), Number: proto.Int32(1),
		Type: descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(), TypeName: proto.String(".p.one.Status"),
	}
	f2Field := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("y"), Number: proto.Int32(1),
		Type: descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(), TypeName: proto.String(".p.two.Status"),
	}
	fd1 := tsFileP2(t, "enumone.proto", "shared2", []*descriptorpb.DescriptorProto{
		{Name: proto.String("User1"), Field: []*descriptorpb.FieldDescriptorProto{f1Field}},
	}, nil, dep1, dep2)
	fd2 := tsFileP2(t, "enumtwo.proto", "shared2", []*descriptorpb.DescriptorProto{
		{Name: proto.String("User2"), Field: []*descriptorpb.FieldDescriptorProto{f2Field}},
	}, nil, dep1, dep2)
	merged := mergeGeneratedPackages(t, []protoreflect.FileDescriptor{dep1, dep2, fd1, fd2}, fd1, fd2)
	for _, want := range []string{
		`import * as p_one from "./p.one";`,
		`import * as p_two from "./p.two";`,
		"x?: p_one.Status | null;",
		"y?: p_two.Status | null;",
	} {
		if !strings.Contains(merged, want) {
			t.Fatalf("merged file missing %q:\n%s", want, merged)
		}
	}
	if strings.Contains(merged, `import type { Status }`) {
		t.Fatalf("duplicate Status binding in merged file:\n%s", merged)
	}
}

// An import binding in one file must not collide with a top-level type
// declared by another file that merges into the same module.
func TestMergedPackageFilesAvoidLocalTypeNames(t *testing.T) {
	dep := tsFileP2(t, "localdep.proto", "a_b", []*descriptorpb.DescriptorProto{
		{Name: proto.String("M")},
	}, nil)
	field := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("x"), Number: proto.Int32(1),
		Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".a_b.M"),
	}
	fd1 := tsFileP2(t, "localone.proto", "shared3", []*descriptorpb.DescriptorProto{
		{Name: proto.String("User"), Field: []*descriptorpb.FieldDescriptorProto{field}},
	}, nil, dep)
	fd2 := tsFileP2(t, "localtwo.proto", "shared3", []*descriptorpb.DescriptorProto{
		{Name: proto.String("a_b")},
	}, nil, dep)
	merged := mergeGeneratedPackages(t, []protoreflect.FileDescriptor{dep, fd1, fd2}, fd1, fd2)
	for _, want := range []string{
		`import * as a_b_ from "./a_b";`,
		"x?: a_b_.IM | null;",
		"export class a_b implements",
	} {
		if !strings.Contains(merged, want) {
			t.Fatalf("merged file missing %q:\n%s", want, merged)
		}
	}
}

func TestMergedPackageFilesAvoidEnumNameShadowing(t *testing.T) {
	dep := tsFileP2(t, "shadowdep.proto", "p.three", nil, []*descriptorpb.EnumDescriptorProto{tsEnum("Status", "A", "B")})
	field := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("x"), Number: proto.Int32(1),
		Type: descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(), TypeName: proto.String(".p.three.Status"),
	}
	fd1 := tsFileP2(t, "shadowone.proto", "shared4", []*descriptorpb.DescriptorProto{
		{Name: proto.String("User"), Field: []*descriptorpb.FieldDescriptorProto{field}},
	}, nil, dep)
	fd2 := tsFileP2(t, "shadowtwo.proto", "shared4", []*descriptorpb.DescriptorProto{
		{Name: proto.String("Status")},
	}, nil, dep)
	merged := mergeGeneratedPackages(t, []protoreflect.FileDescriptor{dep, fd1, fd2}, fd1, fd2)
	for _, want := range []string{
		`import * as p_three from "./p.three";`,
		"x?: p_three.Status | null;",
		"export class Status implements",
	} {
		if !strings.Contains(merged, want) {
			t.Fatalf("merged file missing %q:\n%s", want, merged)
		}
	}
}

func mergeGeneratedPackages(t *testing.T, all []protoreflect.FileDescriptor, files ...protoreflect.FileDescriptor) string {
	t.Helper()
	ctx := tsgen.NewGeneratorContext(all, files)
	generator := tsgen.NewGenerator()
	var merged string
	for _, fd := range files {
		out, err := generator.Generate(ctx, fd)
		if err != nil {
			t.Fatal(err)
		}
		if merged == "" {
			merged = out.MainTS
			continue
		}
		merged = tsgen.MergeTSMain(merged, out.MainTS)
	}
	return merged
}
