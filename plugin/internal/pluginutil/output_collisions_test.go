package pluginutil_test

import (
	"testing"

	"github.com/jinganix/webpb/plugin/internal/pluginutil"
)

// On a case-insensitive filesystem two output names that differ only by
// case are the same file. The plugin must reject the request rather than
// silently dropping one package's generated code.
func TestCheckOutputCollisionsRejectsCaseOnlyNames(t *testing.T) {
	files := map[string]string{
		"Foo.ts": "upper",
		"foo.ts": "lower",
	}
	if err := pluginutil.CheckOutputCollisions(files); err == nil {
		t.Fatal("expected case-only file name collision to be rejected")
	}
}

// Go and Java emit one directory per package. Two packages differing only
// by case put their files in the same directory on macOS/Windows, even
// when the file names inside it differ.
func TestCheckOutputCollisionsRejectsCaseOnlyDirectories(t *testing.T) {
	files := map[string]string{
		"Foo/a.pb.go": "package Foo",
		"foo/b.pb.go": "package foo",
	}
	if err := pluginutil.CheckOutputCollisions(files); err == nil {
		t.Fatal("expected case-only output directory collision to be rejected")
	}
}

func TestCheckOutputCollisionsAcceptsDistinctOutputs(t *testing.T) {
	files := map[string]string{
		"Foo/a.pb.go": "package Foo",
		"Foo/b.pb.go": "package Foo",
		"Bar/a.pb.go": "package Bar",
		"Kind.d.ts":   "enum type",
	}
	if err := pluginutil.CheckOutputCollisions(files); err != nil {
		t.Fatalf("distinct outputs must be accepted: %v", err)
	}
}
