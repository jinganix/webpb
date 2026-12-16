package tsgen_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// A proto package may be a JavaScript reserved word. It is emitted as
// `import * as <package>`, which must be a legal identifier.
func TestReservedWordPackageGetsSafeImportAlias(t *testing.T) {
	base := tsFileP2(t, "class.proto", "class", []*descriptorpb.DescriptorProto{
		{Name: proto.String("M")},
	}, nil)
	field := &descriptorpb.FieldDescriptorProto{
		Name:     proto.String("m"),
		Number:   proto.Int32(1),
		Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
		TypeName: proto.String(".class.M"),
	}
	user := tsFileP2(t, "use.proto", "use", []*descriptorpb.DescriptorProto{
		{Name: proto.String("N"), Field: []*descriptorpb.FieldDescriptorProto{field}},
	}, nil, base)
	all := []protoreflect.FileDescriptor{base, user}
	out, err := tsGen(t, user, all)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !strings.Contains(out, `import * as _class from "./class";`) {
		t.Fatalf("reserved package must get an underscore-prefixed alias:\n%s", out)
	}
	if strings.Contains(out, `import * as class from`) {
		t.Fatalf("reserved word used as import alias:\n%s", out)
	}
}
