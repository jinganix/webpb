package core_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func coreField(t *testing.T, typ descriptorpb.FieldDescriptorProto_Type, label descriptorpb.FieldDescriptorProto_Label, opts *webpb.FieldOpts) protoreflect.FieldDescriptor {
	t.Helper()
	f := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("a"), Number: proto.Int32(1), Type: typ.Enum(), Label: label.Enum(),
	}
	if opts != nil {
		o := &descriptorpb.FieldOptions{}
		proto.SetExtension(o, webpb.E_Opts, opts)
		f.Options = o
	}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return fd.Messages().Get(0).Fields().Get(0)
}

func valid(v *webpb.FieldValidation) *webpb.FieldOpts {
	return &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Valid: v}}
}

func TestValidationRejectsKindMismatches(t *testing.T) {
	str := descriptorpb.FieldDescriptorProto_TYPE_STRING
	i32 := descriptorpb.FieldDescriptorProto_TYPE_INT32
	opt := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
	rep := descriptorpb.FieldDescriptorProto_LABEL_REPEATED
	cases := []struct {
		name string
		typ  descriptorpb.FieldDescriptorProto_Type
		lab  descriptorpb.FieldDescriptorProto_Label
		v    *webpb.FieldValidation
	}{
		{"negative min_len", str, opt, &webpb.FieldValidation{MinLen: proto.Int64(-1)}},
		{"negative max_len", str, opt, &webpb.FieldValidation{MaxLen: proto.Int64(-2)}},
		{"min_len on int32", i32, opt, &webpb.FieldValidation{MinLen: proto.Int64(1)}},
		{"max_len on int32", i32, opt, &webpb.FieldValidation{MaxLen: proto.Int64(1)}},
		{"pattern on int32", i32, opt, &webpb.FieldValidation{Pattern: proto.String("^x$")}},
		{"email on int32", i32, opt, &webpb.FieldValidation{Email: proto.Bool(true)}},
		{"not_blank on int32", i32, opt, &webpb.FieldValidation{NotBlank: proto.Bool(true)}},
		{"min on string", str, opt, &webpb.FieldValidation{Min: proto.String("1")}},
		{"valid on string", str, opt, &webpb.FieldValidation{Valid: proto.Bool(true)}},
		{"pattern on repeated int32", i32, rep, &webpb.FieldValidation{Pattern: proto.String("^x$")}},
		{"go-style named group", str, opt, &webpb.FieldValidation{Pattern: proto.String("(?P<x>a)")}},
		{"pos_flags without pattern", str, opt, &webpb.FieldValidation{PatternFlags: proto.String("q")}},
	}
	for _, tc := range cases {
		field := coreField(t, tc.typ, tc.lab, valid(tc.v))
		if err := core.ValidateFieldValidation(field, tc.v); err == nil {
			t.Errorf("%s: must be rejected", tc.name)
		}
	}
}

func TestValidationAcceptsLegitCombos(t *testing.T) {
	str := descriptorpb.FieldDescriptorProto_TYPE_STRING
	i32 := descriptorpb.FieldDescriptorProto_TYPE_INT32
	opt := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
	rep := descriptorpb.FieldDescriptorProto_LABEL_REPEATED
	cases := []struct {
		name string
		typ  descriptorpb.FieldDescriptorProto_Type
		lab  descriptorpb.FieldDescriptorProto_Label
		v    *webpb.FieldValidation
	}{
		{"string min_len", str, opt, &webpb.FieldValidation{MinLen: proto.Int64(0), MaxLen: proto.Int64(5)}},
		{"repeated min_len", str, rep, &webpb.FieldValidation{MinLen: proto.Int64(1)}},
		{"int min", i32, opt, &webpb.FieldValidation{Min: proto.String("0")}},
	}
	for _, tc := range cases {
		field := coreField(t, tc.typ, tc.lab, valid(tc.v))
		if err := core.ValidateFieldValidation(field, tc.v); err != nil {
			t.Fatalf("%s: legitimate combo must pass: %v", tc.name, err)
		}
	}
}

func augFile(t *testing.T, name, pkg string, msgs ...*descriptorpb.DescriptorProto) protoreflect.FileDescriptor {
	t.Helper()
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String(name), Package: proto.String(pkg), Syntax: proto.String("proto3"),
		MessageType: msgs,
	}, nil)
	if err != nil {
		t.Fatalf("build %s: %v", name, err)
	}
	return fd
}

func msgOpts(o *webpb.OptMessageOpts) *descriptorpb.MessageOptions {
	mo := &descriptorpb.MessageOptions{}
	proto.SetExtension(mo, webpb.E_MOpts, &webpb.MessageOpts{Opt: o})
	return mo
}

func strFieldP(name string, num int32) *descriptorpb.FieldDescriptorProto {
	return &descriptorpb.FieldDescriptorProto{
		Name: proto.String(name), Number: proto.Int32(num),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:  descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
	}
}

func TestAugmentPrefersSamePackageTarget(t *testing.T) {
	fdA := augFile(t, "a.proto", "pa",
		&descriptorpb.DescriptorProto{Name: proto.String("Base"),
			Options: msgOpts(&webpb.OptMessageOpts{Open: proto.Bool(true), FieldReserve: proto.Int32(10)}),
			Field:   []*descriptorpb.FieldDescriptorProto{strFieldP("id", 1)}})
	fdB := augFile(t, "b.proto", "pb",
		&descriptorpb.DescriptorProto{Name: proto.String("Base"),
			Options: msgOpts(&webpb.OptMessageOpts{Open: proto.Bool(true), FieldReserve: proto.Int32(10)}),
			Field:   []*descriptorpb.FieldDescriptorProto{strFieldP("id", 1)}},
		&descriptorpb.DescriptorProto{Name: proto.String("Aug"),
			Options: msgOpts(&webpb.OptMessageOpts{AugmentOf: proto.String("Base")}),
			Field:   []*descriptorpb.FieldDescriptorProto{strFieldP("extra", 1001)}})
	all := []protoreflect.FileDescriptor{fdA, fdB}
	paBase := fdA.Messages().Get(0)
	pbBase := fdB.Messages().Get(0)
	if got := core.GetAugmentFields(all, paBase); len(got) != 0 {
		t.Fatalf("augment from pb must not merge into pa.Base, got %d fields", len(got))
	}
	if got := core.GetAugmentFields(all, pbBase); len(got) != 1 {
		t.Fatalf("augment from pb must merge into pb.Base, got %d fields", len(got))
	}
}
