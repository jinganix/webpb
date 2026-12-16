package gogen_test

import (
	"strings"
	"testing"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/gogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// A repeated field bound to a query placeholder must expand to one
// key=value per element (TS query() / Java formatPath parity). The
// generated WebpbPath used to render it through PathValue, producing a
// single comma-encoded parameter (`ids=1%2C2`) that the Java server
// stores as one collection element.
func TestGoRepeatedQueryPlaceholderUsesQuerySegment(t *testing.T) {
	ids := msgField("ids", 1, "")
	ids.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	ids.Type = descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()
	m := &descriptorpb.DescriptorProto{
		Name:    proto.String("M"),
		Options: msgOptsP(&webpb.OptMessageOpts{Method: proto.String("GET"), Path: proto.String("/list?ids={ids}&format=json")}),
		Field:   []*descriptorpb.FieldDescriptorProto{ids},
	}
	fd := goFile(m)
	out, err := gogen.NewGenerator().Generate([]protoreflect.FileDescriptor{fd}, fd, gogen.Options{})
	if err != nil {
		t.Fatalf("gen: %v", err)
	}
	want := `webpb.JoinQuery("?", webpb.QuerySegment("ids", m.Ids), "format=json")`
	if !strings.Contains(out.Content, want) {
		t.Fatalf("repeated query placeholder must render via QuerySegment:\nwant %s\n%s", want, out.Content)
	}
	if strings.Contains(out.Content, "PathValue(m.Ids)") {
		t.Fatalf("repeated query placeholder must not use comma-joining PathValue:\n%s", out.Content)
	}
}
