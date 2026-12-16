package javagen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/javagen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestJavaRuntimeTypeNamesRejected(t *testing.T) {
	for _, name := range []string{"WebpbMessage", "WebpbMeta"} {
		fd := jFileWithEnums([]*descriptorpb.DescriptorProto{
			jMsg("M", jField("v", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil)),
		}, nil)
		_ = fd
		msg := &descriptorpb.DescriptorProto{
			Name:  proto.String(name),
			Field: []*descriptorpb.FieldDescriptorProto{jField("v", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil)},
		}
		fd2 := jFileWithEnums([]*descriptorpb.DescriptorProto{msg}, nil)
		out, err := javagen.NewGenerator().Generate(fd2, []protoreflect.FileDescriptor{fd2})
		if err == nil {
			content := out["com/example/p/"+name+".java"]
			t.Fatalf("message %s collides with runtime import in generated file:\n%s", name, content)
		}
	}
}

func jFileWithValidationImports(msgs []*descriptorpb.DescriptorProto) protoreflect.FileDescriptor {
	opts := &descriptorpb.FileOptions{JavaPackage: proto.String("com.example.p")}
	proto.SetExtension(opts, webpb.E_FOpts, &webpb.FileOpts{Java: &webpb.JavaFileOpts{Import: []string{
		"jakarta.validation.constraints.Pattern",
		"jakarta.validation.constraints.Min",
		"jakarta.validation.constraints.Max",
		"jakarta.validation.constraints.DecimalMin",
		"jakarta.validation.constraints.DecimalMax",
	}}})
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String("a.proto"), Package: proto.String("p"), Syntax: proto.String("proto2"),
		Options: opts, MessageType: msgs,
	}, nil)
	if err != nil {
		panic(err)
	}
	return fd
}

func TestJavaPatternFlagVNotEmitted(t *testing.T) {
	f := jField("code", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", &webpb.FieldOpts{
		Opt: &webpb.OptFieldOpts{Valid: &webpb.FieldValidation{
			Pattern: proto.String("^a$"), PatternFlags: proto.String("iv"),
		}},
	})
	fd := jFileWithValidationImports([]*descriptorpb.DescriptorProto{jMsg("M", f)})
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	content := out["com/example/p/M.java"]
	if strings.Contains(content, "Pattern.Flag.V") || strings.Contains(content, "Pattern.Flag.IV") {
		t.Fatalf("JS-only flag v must not become a Java Pattern.Flag:\n%s", content)
	}
}

func TestJavaUint64HugeBoundNotBareMin(t *testing.T) {
	f := jField("n", 1, descriptorpb.FieldDescriptorProto_TYPE_UINT64, "", &webpb.FieldOpts{
		Opt: &webpb.OptFieldOpts{Valid: &webpb.FieldValidation{Min: proto.String("18446744073709551615")}},
	})
	fd := jFileWithValidationImports([]*descriptorpb.DescriptorProto{jMsg("M", f)})
	out, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	content := out["com/example/p/M.java"]
	if strings.Contains(content, "@Min(18446744073709551615)") {
		t.Fatalf("bare Java integer literal too large for long:\n%s", content)
	}
}

func TestJavaFloatHexBoundRejected(t *testing.T) {
	f := jField("n", 1, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, "", &webpb.FieldOpts{
		Opt: &webpb.OptFieldOpts{Valid: &webpb.FieldValidation{Min: proto.String("0x1p4")}},
	})
	fd := jFileWithValidationImports([]*descriptorpb.DescriptorProto{jMsg("M", f)})
	if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err == nil {
		t.Fatal("hex-float bound on double must be rejected at generation")
	}
}

type runtimeTypeJResolver struct {
	byPath map[string]protoreflect.FileDescriptor
}

func (r *runtimeTypeJResolver) FindFileByPath(p string) (protoreflect.FileDescriptor, error) {
	if fd, ok := r.byPath[p]; ok {
		return fd, nil
	}
	return nil, protoregistry.NotFound
}
func (r *runtimeTypeJResolver) FindDescriptorByName(n protoreflect.FullName) (protoreflect.Descriptor, error) {
	return nil, protoregistry.NotFound
}

func TestJavaSameNameEnumsFromTwoPackages(t *testing.T) {
	mk := func(name, pkg, javaPkg string) protoreflect.FileDescriptor {
		fd, err := protodesc.FileOptions{AllowUnresolvable: true}.New(&descriptorpb.FileDescriptorProto{
			Name: proto.String(name), Package: proto.String(pkg), Syntax: proto.String("proto2"),
			Options:     &descriptorpb.FileOptions{JavaPackage: proto.String(javaPkg)},
			EnumType:    []*descriptorpb.EnumDescriptorProto{jEnum("Status", "ON", "OFF")},
			MessageType: []*descriptorpb.DescriptorProto{jMsg("Holder", jField("v", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil))},
		}, &runtimeTypeJResolver{byPath: map[string]protoreflect.FileDescriptor{}})
		if err != nil {
			t.Fatalf("build %s: %v", pkg, err)
		}
		return fd
	}
	fdA := mk("a.proto", "pa", "com.a")
	fdB := mk("b.proto", "pb", "com.b")
	fa := jField("a", 1, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".pa.Status", nil)
	fb := jField("b", 2, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".pb.Status", nil)
	fdM, err := protodesc.FileOptions{AllowUnresolvable: true}.New(&descriptorpb.FileDescriptorProto{
		Name: proto.String("m.proto"), Package: proto.String("pc"), Syntax: proto.String("proto2"),
		Options:     &descriptorpb.FileOptions{JavaPackage: proto.String("com.m")},
		Dependency:  []string{"a.proto", "b.proto"},
		MessageType: []*descriptorpb.DescriptorProto{jMsg("M", fa, fb)},
	}, &runtimeTypeJResolver{byPath: map[string]protoreflect.FileDescriptor{"a.proto": fdA, "b.proto": fdB}})
	if err != nil {
		t.Fatalf("build main: %v", err)
	}
	all := []protoreflect.FileDescriptor{fdA, fdB, fdM}
	out, err := javagen.NewGenerator().Generate(fdM, all)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	content := out["com/m/M.java"]
	if strings.Contains(content, "import com.a.Status;") && strings.Contains(content, "import com.b.Status;") {
		t.Fatalf("duplicate simple-name imports for two Status enums:\n%s", content)
	}
}

func TestJavaSamePackageStatusShadowedByImport(t *testing.T) {
	mkEnum := func(name, pkg, javaPkg string) protoreflect.FileDescriptor {
		fd, err := protodesc.FileOptions{AllowUnresolvable: true}.New(&descriptorpb.FileDescriptorProto{
			Name: proto.String(name), Package: proto.String(pkg), Syntax: proto.String("proto2"),
			Options:  &descriptorpb.FileOptions{JavaPackage: proto.String(javaPkg)},
			EnumType: []*descriptorpb.EnumDescriptorProto{jEnum("Status", "ON", "OFF")},
		}, &runtimeTypeJResolver{byPath: map[string]protoreflect.FileDescriptor{}})
		if err != nil {
			t.Fatalf("build %s: %v", pkg, err)
		}
		return fd
	}
	fdA := mkEnum("a.proto", "pa", "com.a")
	fdLocal := mkEnum("local.proto", "pc", "com.m")
	fa := jField("a", 1, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".pa.Status", nil)
	fb := jField("b", 2, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".pc.Status", nil)
	fdM, err := protodesc.FileOptions{AllowUnresolvable: true}.New(&descriptorpb.FileDescriptorProto{
		Name: proto.String("m.proto"), Package: proto.String("pc"), Syntax: proto.String("proto2"),
		Options:     &descriptorpb.FileOptions{JavaPackage: proto.String("com.m")},
		Dependency:  []string{"a.proto", "local.proto"},
		MessageType: []*descriptorpb.DescriptorProto{jMsg("M", fa, fb)},
	}, &runtimeTypeJResolver{byPath: map[string]protoreflect.FileDescriptor{"a.proto": fdA, "local.proto": fdLocal}})
	if err != nil {
		t.Fatalf("build main: %v", err)
	}
	all := []protoreflect.FileDescriptor{fdA, fdLocal, fdM}
	out, err := javagen.NewGenerator().Generate(fdM, all)
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	content := out["com/m/M.java"]
	// Field b must resolve to com.m.Status. With `import com.a.Status;`
	// present, a bare `Status` for b silently means com.a.Status.
	if strings.Contains(content, "import com.a.Status;") && strings.Contains(content, "Status b;") && !strings.Contains(content, "com.m.Status b;") {
		t.Fatalf("same-package Status field shadowed by cross-package import:\n%s", content)
	}
}

func TestJavaPathThroughRepeatedRejected(t *testing.T) {
	items := jField("items", 1, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".p.Inner", nil)
	items.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	inner := &descriptorpb.DescriptorProto{
		Name:  proto.String("Inner"),
		Field: []*descriptorpb.FieldDescriptorProto{jField("name", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", nil)},
	}
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Path: proto.String("/x/{items.name}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{items},
	}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{msg, inner}, nil)
	if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err == nil {
		t.Fatal("path accessor traversing repeated field must be rejected")
	}
}

func TestJavaPathOmittedFieldRejected(t *testing.T) {
	secret := jField("secret", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "", &webpb.FieldOpts{
		Opt: &webpb.OptFieldOpts{Omitted: proto.Bool(true)},
	})
	msg := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: jMsgOpts(&webpb.OptMessageOpts{Path: proto.String("/x/{secret}")}),
		Field:   []*descriptorpb.FieldDescriptorProto{secret},
	}
	fd := jFileWithEnums([]*descriptorpb.DescriptorProto{msg}, nil)
	if _, err := javagen.NewGenerator().Generate(fd, []protoreflect.FileDescriptor{fd}); err == nil {
		t.Fatal("path referencing omitted field must be rejected (field is not generated)")
	}
}
