package goplugin_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/gogen"
	"github.com/jinganix/webpb/plugin/internal/pluginutil"
	"github.com/jinganix/webpb/plugin/internal/testutil"
)

var goDumps = append(
	append(proto2Dumps(), "proto2_errors"),
	append(proto3Dumps(), "proto3_errors")...,
)

func generateGoFiles(t *testing.T, dump string) map[string]string {
	t.Helper()
	ctx, err := testutil.CreateContext(dump)
	if err != nil {
		t.Fatalf("create context: %v", err)
	}
	generator := gogen.NewGenerator()
	options := gogen.Options{}
	files := map[string]string{}
	packageName := ""
	for _, fd := range ctx.TargetDescriptors {
		output, err := generator.Generate(ctx.Descriptors, fd, options)
		if err != nil {
			if shouldExpectError(dump, fd.Path()) {
				continue
			}
			t.Fatalf("generate %s: %v", fd.Path(), err)
		}
		if packageName == "" {
			packageName = generator.PackageFor(fd, options)
		}
		if output.Content != "" {
			// Dumps of the message_extends cases contain two BaseType.proto
			// files whose generated output shares a name; the real plugin
			// rejects the request, but these goldens keep the last file to
			// exercise per-proto generation. Command-level tests cover the
			// plugin's duplicate-file rejection.
			files[output.Name] = output.Content
		}
	}
	if len(files) > 0 && packageName != "" {
		helpers := generator.HelpersFile(packageName)
		files[helpers.Name] = helpers.Content
	}
	// The real plugin rejects case-insensitive output collisions; the
	// golden harness must fail on the same request too.
	if err := pluginutil.CheckOutputCollisions(files); err != nil {
		t.Fatalf("output collision: %v", err)
	}
	return files
}

// normalizeGolden collapses whitespace so gofmt drift across Go toolchains
// does not fail the comparison while token differences still do.
func normalizeGolden(value string) string {
	lines := make([]string, 0, 64)
	for _, line := range strings.Split(value, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		lines = append(lines, strings.Join(fields, " "))
	}
	return strings.Join(lines, "\n")
}

func TestGoGolden(t *testing.T) {
	for _, dump := range goDumps {
		dump := dump
		t.Run(dump, func(t *testing.T) {
			files := generateGoFiles(t, dump)
			if len(files) == 0 {
				return
			}
			formatted, err := testutil.FormatGoldenFiles("go", files)
			if err != nil {
				t.Fatalf("format golden: %v", err)
			}
			for key, content := range formatted {
				expected, err := testutil.ReadExpected("go", dump, key)
				if err != nil {
					if os.IsNotExist(err) {
						t.Fatalf("unexpected output without golden %s/%s", dump, key)
					}
					t.Fatalf("read expected %s/%s: %v", dump, key, err)
				}
				// gofmt output differs between Go toolchains (for example
				// struct tag alignment), so compare normalized tokens.
				if normalizeGolden(content) != normalizeGolden(expected) {
					t.Fatalf("mismatch for %s/%s", dump, key)
				}
			}
			if !isErrorDump(dump) {
				root := filepath.Join(testutil.RepoRoot(), "plugin", "testdata", "go", dump)
				var expectedKeys []string
				err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
					if err != nil {
						return err
					}
					if d.IsDir() {
						return nil
					}
					rel, err := filepath.Rel(root, path)
					if err != nil {
						return err
					}
					expectedKeys = append(expectedKeys, filepath.ToSlash(rel))
					return nil
				})
				if err != nil {
					t.Fatalf("list expected %s: %v", dump, err)
				}
				for _, key := range expectedKeys {
					if _, ok := formatted[key]; !ok {
						t.Fatalf("orphan golden without generator output %s/%s", dump, key)
					}
				}
			}
		})
	}
}
