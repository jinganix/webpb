package tsgen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// The TS runtime's toAlias/unwrapMessage drops a "webpbMeta" source key
// (it carries the generated meta method), so an explicit alias spelled
// webpbMeta would silently lose the field's inbound value. Reject it at
// codegen like the unsafe keys.
func TestTsWebpbMetaAliasRejected(t *testing.T) {
	f := fieldOpts(strField("name", 1, ""), &webpb.FieldOpts{Ts: &webpb.TsFieldOpts{Alias: proto.String("webpbMeta")}})
	msg := &descriptorpb.DescriptorProto{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}
	fd := tsFile([]*descriptorpb.DescriptorProto{msg}, nil)
	all := []protoreflect.FileDescriptor{fd}
	if _, err := tsGenerate(t, fd, all); err == nil {
		t.Fatal("alias webpbMeta is dropped by the TS runtime toAlias and must be rejected at generation")
	}
}

func tsEnumValueWithWire(name string, num int32, wire string) *descriptorpb.EnumValueDescriptorProto {
	ev := &descriptorpb.EnumValueDescriptorProto{Name: proto.String(name), Number: proto.Int32(num)}
	o := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(o, webpb.E_VOpts, &webpb.EnumValueOpts{Opt: &webpb.OptEnumValueOpts{Value: proto.String(wire)}})
	ev.Options = o
	return ev
}

func tsStringEnumWithWires() *descriptorpb.EnumDescriptorProto {
	e := &descriptorpb.EnumDescriptorProto{Name: proto.String("Status"), Value: []*descriptorpb.EnumValueDescriptorProto{
		tsEnumValueWithWire("STATUS_ON", 0, "on"),
		tsEnumValueWithWire("STATUS_OFF", 1, ""),
	}}
	o := &descriptorpb.EnumOptions{}
	proto.SetExtension(o, webpb.E_EOpts, &webpb.EnumOpts{Opt: &webpb.OptEnumOpts{StringValue: proto.Bool(true)}})
	e.Options = o
	return e
}

// An explicitly declared empty wire string (value: "") is a deliberate
// enum representation, not an unset value: it must render as "" rather
// than falling back to the member name.
func TestTsExplicitEmptyStringEnumValueKept(t *testing.T) {
	fd := tsFile(nil, []*descriptorpb.EnumDescriptorProto{tsStringEnumWithWires()})
	all := []protoreflect.FileDescriptor{fd}
	out, err := tsGenerate(t, fd, all)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out, `STATUS_OFF = ""`) {
		t.Fatalf("explicit empty string enum value must render as \"\":\n%s", out)
	}
	if !strings.Contains(out, `STATUS_ON = "on"`) {
		t.Fatalf("non-empty string enum value must render as \"on\":\n%s", out)
	}
}
