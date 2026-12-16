package gogen_test

import (
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/gogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// An import alias lives in the file scope, while the generated helper and
// the New<Type>/<Type>Class symbols live in the package scope. Reusing one
// of those names for an imported package made go build fail with
// "already declared through import of package" or "use of package ... not
// in selector", for example a go_package named webpbPtr beside a proto2
// default field that calls webpbPtr(...).
func TestGoImportAliasAvoidsGeneratedPackageSymbols(t *testing.T) {
	cases := []struct {
		name        string
		goPkg       string
		field       *descriptorpb.FieldDescriptorProto
		wantAlias   string
		wantPresent string
	}{
		{
			name:  "helper function name",
			goPkg: "example.com/a;webpbPtr",
			field: &descriptorpb.FieldDescriptorProto{
				Name: proto.String("y"), Number: proto.Int32(1),
				Label:        descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:         descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
				DefaultValue: proto.String("hi"),
			},
			wantAlias:   `webpbPtrpb "example.com/a"`,
			wantPresent: `Y: webpbPtr("hi")`,
		},
		{
			name:  "derived constant name",
			goPkg: "example.com/a;BClass",
			field: &descriptorpb.FieldDescriptorProto{
				Name: proto.String("y"), Number: proto.Int32(2),
				Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:  descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			},
			wantAlias: `BClasspb "example.com/a"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shared := &descriptorpb.DescriptorProto{Name: proto.String("A"),
				Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
			fdA := goBuildFile(t, goFileProto("a.proto", "a", tc.goPkg, shared))
			ref := &descriptorpb.FieldDescriptorProto{
				Name: proto.String("n"), Number: proto.Int32(3),
				Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
				TypeName: proto.String(".a.A"),
			}
			b := &descriptorpb.DescriptorProto{Name: proto.String("B"),
				Field: []*descriptorpb.FieldDescriptorProto{tc.field, ref}}
			fb := &descriptorpb.FileDescriptorProto{
				Name: proto.String("b.proto"), Package: proto.String("b"),
				Syntax:      proto.String("proto2"),
				MessageType: []*descriptorpb.DescriptorProto{b},
				Options:     &descriptorpb.FileOptions{GoPackage: proto.String("example.com/b;webpbpb")},
				Dependency:  []string{"a.proto"},
			}
			fdB := goBuildFile(t, fb, fdA)
			out, err := gogen.NewGenerator().Generate(
				[]protoreflect.FileDescriptor{fdA, fdB}, fdB, gogen.Options{})
			if err != nil {
				t.Fatalf("generate: %v", err)
			}
			if !strings.Contains(out.Content, tc.wantAlias) {
				t.Fatalf("import alias %q missing:\n%s", tc.wantAlias, out.Content)
			}
			if tc.wantPresent != "" && !strings.Contains(out.Content, tc.wantPresent) {
				t.Fatalf("%q missing:\n%s", tc.wantPresent, out.Content)
			}
		})
	}
}
