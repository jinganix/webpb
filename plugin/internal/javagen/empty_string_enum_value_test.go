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

func javaEnumValueWithWire(name string, num int32, wire string) *descriptorpb.EnumValueDescriptorProto {
	ev := &descriptorpb.EnumValueDescriptorProto{Name: proto.String(name), Number: proto.Int32(num)}
	o := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(o, webpb.E_VOpts, &webpb.EnumValueOpts{Opt: &webpb.OptEnumValueOpts{Value: proto.String(wire)}})
	ev.Options = o
	return ev
}

// An explicitly declared empty wire string (value: "") must render as
// "" in Java string enums, not fall back to the member name.
func TestJavaExplicitEmptyStringEnumValueKept(t *testing.T) {
	e := &descriptorpb.EnumDescriptorProto{Name: proto.String("Status"), Value: []*descriptorpb.EnumValueDescriptorProto{
		javaEnumValueWithWire("STATUS_ON", 0, "on"),
		javaEnumValueWithWire("STATUS_OFF", 1, ""),
	}}
	o := &descriptorpb.EnumOptions{}
	proto.SetExtension(o, webpb.E_EOpts, &webpb.EnumOpts{Opt: &webpb.OptEnumOpts{StringValue: proto.Bool(true)}})
	e.Options = o
	fd := jFileWithEnums(nil, []*descriptorpb.EnumDescriptorProto{e})
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	var b strings.Builder
	for _, content := range out {
		b.WriteString(content)
	}
	joined := b.String()
	if !strings.Contains(joined, `STATUS_OFF("")`) {
		t.Fatalf("explicit empty string enum value must render as \"\":\n%s", joined)
	}
	if !strings.Contains(joined, `STATUS_ON("on")`) {
		t.Fatalf("non-empty string enum value must render as \"on\":\n%s", joined)
	}
}
