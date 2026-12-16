package javagen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/javagen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func jMsg(name string, fields ...*descriptorpb.FieldDescriptorProto) *descriptorpb.DescriptorProto {
	return &descriptorpb.DescriptorProto{Name: proto.String(name), Field: fields}
}

func jEnum(name string, values ...string) *descriptorpb.EnumDescriptorProto {
	e := &descriptorpb.EnumDescriptorProto{Name: proto.String(name)}
	for i, v := range values {
		e.Value = append(e.Value, &descriptorpb.EnumValueDescriptorProto{
			Name: proto.String(v), Number: proto.Int32(int32(i)),
		})
	}
	return e
}

func jFileWithEnums(msgs []*descriptorpb.DescriptorProto, enums []*descriptorpb.EnumDescriptorProto) protoreflect.FileDescriptor {
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"),
		Options:     &descriptorpb.FileOptions{JavaPackage: proto.String("com.example.p")},
		MessageType: msgs,
		EnumType:    enums,
	}, nil)
	if err != nil {
		panic(err)
	}
	return fd
}

func TestJavaEnumDerivedFilenameCollisionsRejected(t *testing.T) {
	// enum Foo generates FooValues.java; message FooValues also writes there.
	fd := jFileWithEnums(
		[]*descriptorpb.DescriptorProto{jMsg("FooValues", jField("v", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil))},
		[]*descriptorpb.EnumDescriptorProto{jEnum("Foo", "A")},
	)
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		return // rejected: acceptable
	}
	vals, hasVals := out["com/example/p/FooValues.java"]
	// The message class must survive somewhere; if FooValues.java holds the
	// enum-values interface, the message was silently overwritten.
	if hasVals && strings.Contains(vals, "interface FooValues") && !strings.Contains(vals, "class FooValues") {
		t.Fatalf("message FooValues silently overwritten by enum Foo values interface:\n%s", vals)
	}
	// enum Foo + enum FooValues
	fd2 := jFileWithEnums(nil, []*descriptorpb.EnumDescriptorProto{jEnum("Foo", "A"), jEnum("FooValues", "B")})
	out2, err2 := javagen.NewGenerator().Generate(fd2, []protoreflect.FileDescriptor{fd2})
	if err2 == nil {
		vals2 := out2["com/example/p/FooValues.java"]
		if strings.Contains(vals2, "interface FooValues") && !strings.Contains(vals2, "enum FooValues") {
			t.Fatalf("enum FooValues silently overwritten by enum Foo values interface:\n%s", vals2)
		}
	}
	_ = webpb.E_Opts
}

func TestJavaFieldCollidesWithGeneratedConstantsRejected(t *testing.T) {
	for _, name := range []string{"WEBPB_METHOD", "WEBPB_CONTEXT", "WEBPB_PATH", "WEBPB_META"} {
		fd := jFileWithEnums([]*descriptorpb.DescriptorProto{
			jMsg("M", jField(name, 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil)),
		}, nil)
		if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err == nil {
			t.Fatalf("field %s collides with generated constant and must be rejected", name)
		}
	}
}

func TestJavaEnumValueNamedValueRejected(t *testing.T) {
	fd := jFileWithEnums(nil, []*descriptorpb.EnumDescriptorProto{jEnum("E", "value")})
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err == nil {
		content := out["com/example/p/E.java"]
		if strings.Contains(content, "value(") && strings.Contains(content, "private Integer value;") {
			t.Fatalf("enum constant value duplicates private field value:\n%s", content)
		}
		t.Fatalf("enum value named value must be rejected, generated:\n%s", content)
	}
}
