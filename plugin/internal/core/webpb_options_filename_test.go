package core_test

import (
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

type webpbOptionsFileResolver struct {
	byPath map[string]protoreflect.FileDescriptor
}

func (r *webpbOptionsFileResolver) FindFileByPath(p string) (protoreflect.FileDescriptor, error) {
	if fd, ok := r.byPath[p]; ok {
		return fd, nil
	}
	return nil, protoregistry.NotFound
}

func (r *webpbOptionsFileResolver) FindDescriptorByName(n protoreflect.FullName) (protoreflect.Descriptor, error) {
	return nil, protoregistry.NotFound
}

func webpbOptionsFile(t *testing.T, name, requiredTemplate string) protoreflect.FileDescriptor {
	t.Helper()
	fo := &descriptorpb.FileOptions{}
	proto.SetExtension(fo, webpb.E_FOpts, &webpb.FileOpts{Java: &webpb.JavaFileOpts{
		Validation: &webpb.JavaValidationMapping{RequiredTemplate: proto.String(requiredTemplate)},
	}})
	fd, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name: proto.String(name), Package: proto.String("opts"), Syntax: proto.String("proto2"),
		Options: fo,
	}, nil)
	if err != nil {
		t.Fatalf("build %s: %v", name, err)
	}
	return fd
}

// A dependency whose file name merely contains "WebpbOptions.proto" as a
// substring (FakeWebpbOptions.proto) is not the shared options file: its
// (f_opts) must not become the project-wide validation defaults.
func TestWebpbOptionsFilenameMustMatchExactly(t *testing.T) {
	fake := webpbOptionsFile(t, "fake/FakeWebpbOptions.proto", "@NotBlank")
	reala := webpbOptionsFile(t, "opts/WebpbOptions.proto", "@NotEmpty")
	for _, tc := range []struct {
		name string
		dep  protoreflect.FileDescriptor
		want string
	}{
		{"fake substring name is ignored", fake, core.DefaultJavaRequiredTemplate},
		{"real WebpbOptions.proto is honored", reala, "@NotEmpty"},
	} {
		p := &descriptorpb.FileDescriptorProto{
			Name: proto.String("m.proto"), Package: proto.String("m"), Syntax: proto.String("proto2"),
			Dependency: []string{tc.dep.Path()},
		}
		r := &webpbOptionsFileResolver{byPath: map[string]protoreflect.FileDescriptor{tc.dep.Path(): tc.dep}}
		user, err := protodesc.FileOptions{AllowUnresolvable: true}.New(p, r)
		if err != nil {
			t.Fatalf("%s: build user file: %v", tc.name, err)
		}
		mapping := core.ResolveJavaValidationMapping(user)
		if got := mapping.GetRequiredTemplate(); got != tc.want {
			t.Fatalf("%s: required_template = %q, want %q", tc.name, got, tc.want)
		}
	}
}
