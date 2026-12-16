package gogen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/gogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

type resolver struct {
	byPath map[string]protoreflect.FileDescriptor
}

func (r *resolver) FindFileByPath(path string) (protoreflect.FileDescriptor, error) {
	if fd, ok := r.byPath[path]; ok {
		return fd, nil
	}
	return nil, protoregistry.NotFound
}

func (r *resolver) FindDescriptorByName(name protoreflect.FullName) (protoreflect.Descriptor, error) {
	return nil, protoregistry.NotFound
}

func goBuildFile(t *testing.T, protoFile *descriptorpb.FileDescriptorProto, deps ...protoreflect.FileDescriptor) protoreflect.FileDescriptor {
	t.Helper()
	byPath := map[string]protoreflect.FileDescriptor{}
	for _, d := range deps {
		byPath[d.Path()] = d
	}
	fd, err := protodesc.FileOptions{AllowUnresolvable: true}.New(protoFile, &resolver{byPath: byPath})
	if err != nil {
		t.Fatalf("build %s: %v", protoFile.GetName(), err)
	}
	return fd
}

func goFileProto(name, pkg, goPkg string, msgs ...*descriptorpb.DescriptorProto) *descriptorpb.FileDescriptorProto {
	p := &descriptorpb.FileDescriptorProto{
		Name: proto.String(name), Package: proto.String(pkg), Syntax: proto.String("proto3"),
		MessageType: msgs,
	}
	if goPkg != "" {
		p.Options = &descriptorpb.FileOptions{GoPackage: proto.String(goPkg)}
	}
	return p
}

func TestGoCrossPackageFieldTypeQualified(t *testing.T) {
	shared := &descriptorpb.DescriptorProto{Name: proto.String("Shared"),
		Field: []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")}}
	fdA := goBuildFile(t, goFileProto("shared/shared.proto", "shared", "example.com/shared;shared", shared))
	api := &descriptorpb.DescriptorProto{Name: proto.String("Api"),
		Field: []*descriptorpb.FieldDescriptorProto{msgField("shared", 1, ".shared.Shared")}}
	protoB := goFileProto("api/api.proto", "api", "example.com/api;api", api)
	protoB.Dependency = []string{"shared/shared.proto"}
	fdB := goBuildFile(t, protoB, fdA)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fdA, fdB}, fdB, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, `"example.com/shared"`) {
		t.Fatalf("cross-package field type must be imported:\n%s", out.Content)
	}
	if !strings.Contains(out.Content, "Shared *shared.Shared") {
		t.Fatalf("cross-package field type must be qualified:\n%s", out.Content)
	}
}

func TestGoWellKnownAnyFieldQualified(t *testing.T) {
	anyMsg := &descriptorpb.DescriptorProto{Name: proto.String("Any"),
		Field: []*descriptorpb.FieldDescriptorProto{msgField("type_url", 1, "")}}
	fdAny := goBuildFile(t, goFileProto("google/protobuf/any.proto", "google.protobuf",
		"google.golang.org/protobuf/types/known/anypb;anypb", anyMsg))
	api := &descriptorpb.DescriptorProto{Name: proto.String("Api"),
		Field: []*descriptorpb.FieldDescriptorProto{msgField("payload", 1, ".google.protobuf.Any")}}
	protoB := goFileProto("api/api.proto", "api", "example.com/api;api", api)
	protoB.Dependency = []string{"google/protobuf/any.proto"}
	fdB := goBuildFile(t, protoB, fdAny)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fdAny, fdB}, fdB, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, "anypb.Any") || !strings.Contains(out.Content, "google.golang.org/protobuf/types/known/anypb") {
		t.Fatalf("google.protobuf.Any field must reference anypb.Any with import:\n%s", out.Content)
	}
}

func TestGoSubtypePropFromExtendedParentFieldAutoAlias(t *testing.T) {
	kindF := fieldOpts(msgField("kind", 1, ""), &webpb.FieldOpts{Go: &webpb.GoFieldOpts{AutoAlias: proto.Bool(true)}})
	gp := &descriptorpb.DescriptorProto{Name: proto.String("GP"),
		Field: []*descriptorpb.FieldDescriptorProto{kindF}}
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("GP"), SubType: proto.String("kind")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("w", 1, "")},
	}
	fd := goFile(gp, base, sub)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, `data["a"]`) {
		t.Fatalf("subtype dispatch must read the field-level auto alias a for the inherited kind field:\n%s", out.Content)
	}
}

func TestGoCrossPackageSubtypeRegistrationQualified(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsP(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("type", 1, "")},
	}
	fdBase := goBuildFile(t, goFileProto("base/base.proto", "basepkg", "example.com/base;basepkg", base))
	sub := &descriptorpb.DescriptorProto{
		Name:    proto.String("Sub"),
		Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("basepkg.Base"), SubValues: []string{"x"}}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	protoB := goFileProto("api/api.proto", "api", "example.com/api;api", sub)
	protoB.Dependency = []string{"base/base.proto"}
	fdSub := goBuildFile(t, protoB, fdBase)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fdBase, fdSub}, fdSub, gogen.Options{})
	if err != nil {
		t.Fatalf("gen sub file: %v", err)
	}
	if !strings.Contains(out.Content, "basepkg.BaseSubTypes.Register") {
		t.Fatalf("cross-package subtype registration must target the base package registry:\n%s", out.Content)
	}
}

func TestGoDuplicateSubValueRejected(t *testing.T) {
	base := &descriptorpb.DescriptorProto{
		Name:    proto.String("Base"),
		Options: msgOptsP(&webpb.OptMessageOpts{SubType: proto.String("type")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("type", 1, "")},
	}
	mkSub := func(name string) *descriptorpb.DescriptorProto {
		return &descriptorpb.DescriptorProto{
			Name:    proto.String(name),
			Options: msgOptsP(&webpb.OptMessageOpts{Extends: proto.String("Base"), SubValues: []string{"x"}}),
			Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
		}
	}
	fd := goFile(base, mkSub("SubA"), mkSub("SubB"))
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
		t.Fatal("duplicate sub_value x for one base must be rejected instead of silently overwriting the registry entry")
	}
}

func TestGoPathNormalizedLeadingSlash(t *testing.T) {
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsP(&webpb.OptMessageOpts{Path: proto.String("test/{v}/")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	fd := goFile(msg)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, `"/test/%v"`) {
		t.Fatalf("Go WebpbPath must normalize like TS/Java (leading slash, no trailing slash):\n%s", out.Content)
	}
}

func TestGoEmptyKeyQueryPlaceholder(t *testing.T) {
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsP(&webpb.OptMessageOpts{Path: proto.String("/x?={v}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{msgField("v", 1, "")},
	}
	fd := goFile(msg)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	if !strings.Contains(out.Content, `webpb.QuerySegment("", m.V)`) {
		t.Fatalf("empty-key placeholder must bind the field, got:\n%s", out.Content)
	}
}

func TestGoPathThroughRepeatedRejected(t *testing.T) {
	items := msgField("items", 1, ".p.Inner")
	items.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"),
		Field: []*descriptorpb.FieldDescriptorProto{msgField("name", 1, "")}}
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsP(&webpb.OptMessageOpts{Path: proto.String("/x/{items.name}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{items},
	}
	fd := goFile(msg, inner)
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
		t.Fatal("path accessor traversing repeated field must be rejected")
	}
}

func TestGoPathOmittedFieldRejected(t *testing.T) {
	secret := fieldOpts(msgField("secret", 1, ""), &webpb.FieldOpts{Opt: &webpb.OptFieldOpts{Omitted: proto.Bool(true)}})
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsP(&webpb.OptMessageOpts{Path: proto.String("/x/{secret}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{secret},
	}
	fd := goFile(msg)
	if _, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{}); err == nil {
		t.Fatal("path referencing generically-omitted field must be rejected (field is not in the struct)")
	}
}
