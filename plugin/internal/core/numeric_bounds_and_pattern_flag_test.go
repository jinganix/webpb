package core_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func field(t *testing.T, typ descriptorpb.FieldDescriptorProto_Type, valid *webpb.FieldValidation) protoreflect.FieldDescriptor {
	t.Helper()
	f := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("f"), Number: proto.Int32(1),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:  typ.Enum(),
	}
	o := &descriptorpb.FieldOptions{}
	proto.SetExtension(o, webpb.E_Opts, &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Valid: valid}})
	f.Options = o
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}}},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return fd.Messages().Get(0).Fields().Get(0)
}

func TestTsMapFieldSizeAndValidDecoratorsSkipped(t *testing.T) {
	entry := &descriptorpb.DescriptorProto{
		Name:    proto.String("AttrsEntry"),
		Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
		Field: []*descriptorpb.FieldDescriptorProto{
			{Name: proto.String("key"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
			{Name: proto.String("value"), Number: proto.Int32(2), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".p.Inner")},
		},
	}
	f := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("attrs"), Number: proto.Int32(1),
		Label: descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
		Type:  descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".p.M.AttrsEntry"),
	}
	valid := &webpb.FieldValidation{MinLen: proto.Int64(1), Valid: proto.Bool(true)}
	o := &descriptorpb.FieldOptions{}
	proto.SetExtension(o, webpb.E_Opts, &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Valid: valid}})
	f.Options = o
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"), Field: []*descriptorpb.FieldDescriptorProto{
		{Name: proto.String("v"), Number: proto.Int32(1), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()},
	}}
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("M"), Field: []*descriptorpb.FieldDescriptorProto{f}, NestedType: []*descriptorpb.DescriptorProto{entry}},
			inner,
		},
	}, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	field := fd.Messages().Get(0).Fields().Get(0)
	out := strings.Join(core.RenderTsFieldValidation(field, valid,
		core.ResolveTsValidationMapping(fd)), " ")
	if strings.Contains(out, "ArrayMinSize") || strings.Contains(out, "ArrayMaxSize") {
		t.Fatalf("map field must not get ArrayMinSize (class-validator requires a real array, would always fail): %s", out)
	}
	if strings.Contains(out, "ValidateNested") {
		t.Fatalf("map field must not get ValidateNested({each:true}) (cannot cascade into Record values): %s", out)
	}
}

func TestJavaPatternFlagVNotEmitted(t *testing.T) {
	for flags, wantKeep := range map[string]string{"v": "", "iv": "CASE_INSENSITIVE"} {
		field := field(t, descriptorpb.FieldDescriptorProto_TYPE_STRING,
			&webpb.FieldValidation{Pattern: proto.String("^a$"), PatternFlags: proto.String(flags)})
		out := strings.Join(core.RenderJavaFieldValidation(field, core.GetFieldValidation(field),
			core.ResolveJavaValidationMapping(field.Parent().(protoreflect.MessageDescriptor).ParentFile())), " ")
		if strings.Contains(out, "Pattern.Flag.V") || strings.Contains(out, "Pattern.Flag.IV") {
			t.Fatalf("flags %q: JS-only v must not become a Java Pattern.Flag: %s", flags, out)
		}
		if wantKeep != "" && !strings.Contains(out, wantKeep) {
			t.Fatalf("flags %q: must keep %s mapping: %s", flags, wantKeep, out)
		}
	}
}

func TestFloatNumericBoundRejectsHexAndUnderscore(t *testing.T) {
	for _, bound := range []string{"0x1p4", "1_0", "1_0.5"} {
		v := &webpb.FieldValidation{Min: proto.String(bound)}
		field := field(t, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, v)
		if err := core.ValidateFieldValidation(field, v); err == nil {
			t.Fatalf("double bound %q must be rejected (Java BigDecimal / TS literal cannot parse it)", bound)
		}
	}
	for _, bound := range []string{"1e3", ".5", "+1.5", "-2"} {
		v := &webpb.FieldValidation{Min: proto.String(bound)}
		field := field(t, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, v)
		if err := core.ValidateFieldValidation(field, v); err != nil {
			t.Fatalf("double bound %q must be accepted: %v", bound, err)
		}
	}
}

func TestJavaUint64HugeBoundUsesDecimalTemplate(t *testing.T) {
	v := &webpb.FieldValidation{Min: proto.String("18446744073709551615")}
	field := field(t, descriptorpb.FieldDescriptorProto_TYPE_UINT64, v)
	out := strings.Join(core.RenderJavaFieldValidation(field, v,
		core.ResolveJavaValidationMapping(field.Parent().(protoreflect.MessageDescriptor).ParentFile())), " ")
	if strings.Contains(out, "@Min(18446744073709551615)") {
		t.Fatalf("uint64 max bound as bare Java integer literal does not compile: %s", out)
	}
	if !strings.Contains(out, "18446744073709551615") {
		t.Fatalf("bound must still be rendered: %s", out)
	}
}

// Adjacent integers above 2^53 and long decimals round to the same
// float64, so the min > max check must compare exactly instead of
// through ParseFloat.
func TestValidationMinMaxExactBeyondFloatPrecision(t *testing.T) {
	cases := []struct {
		name string
		typ  descriptorpb.FieldDescriptorProto_Type
		min  string
		max  string
	}{
		{"int64 adjacent above 2^53", descriptorpb.FieldDescriptorProto_TYPE_INT64, "9007199254740993", "9007199254740992"},
		{"uint64 adjacent at max", descriptorpb.FieldDescriptorProto_TYPE_UINT64, "18446744073709551615", "18446744073709551614"},
		{"decimal beyond double precision", descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, "0.10000000000000000001", "0.1"},
	}
	for _, tc := range cases {
		valid := &webpb.FieldValidation{Min: proto.String(tc.min), Max: proto.String(tc.max)}
		f := field(t, tc.typ, valid)
		if err := core.ValidateFieldValidation(f, valid); err == nil {
			t.Fatalf("%s: min %s > max %s must be rejected", tc.name, tc.min, tc.max)
		}
	}
	// Equal bounds stay legal.
	f := field(t, descriptorpb.FieldDescriptorProto_TYPE_INT64, &webpb.FieldValidation{Min: proto.String("9007199254740993"), Max: proto.String("9007199254740993")})
	valid := &webpb.FieldValidation{Min: proto.String("9007199254740993"), Max: proto.String("9007199254740993")}
	if err := core.ValidateFieldValidation(f, valid); err != nil {
		t.Fatalf("equal bounds must pass: %v", err)
	}
}
