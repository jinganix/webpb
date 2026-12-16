package goplugin_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/javagen"
	"github.com/jinganix/webpb/plugin/internal/pluginutil"
	"github.com/jinganix/webpb/plugin/internal/testutil"
)

var javaDumps = append(proto2Dumps(), proto3Dumps()...)

var javaErrorDumps = []string{
	"proto2_errors",
	"proto3_errors",
}

// Files inside otherwise-valid dumps that Java generation must reject:
// ExtendsEmptyPackage.proto is in a named Java package but extends and
// references NoPackage from the default package, which javac forbids
// named-package code from referencing.
var javaErrorFiles = map[string][]string{
	"proto2_imports": {"ExtendsEmptyPackage.proto"},
	"proto3_imports": {"ExtendsEmptyPackage.proto"},
}

func shouldExpectJavaError(dump, protoPath string) bool {
	for _, name := range javaErrorFiles[dump] {
		if strings.HasSuffix(protoPath, name) {
			return true
		}
	}
	return false
}

func TestJavaGolden(t *testing.T) {
	generator := javagen.NewGenerator()
	for _, dump := range javaDumps {
		dump := dump
		t.Run(dump, func(t *testing.T) {
			ctx, err := testutil.CreateContext(dump)
			if err != nil {
				t.Fatalf("create context: %v", err)
			}
			generated := map[string]string{}
			for _, fd := range ctx.TargetDescriptors {
				files, err := generator.Generate(fd, ctx.Descriptors)
				if err != nil {
					if shouldExpectJavaError(dump, fd.Path()) {
						continue
					}
					t.Fatalf("generate %s: %v", fd.Path(), err)
				}
				for name, content := range files {
					key := strings.TrimPrefix(name, "/")
					if existing, ok := generated[key]; ok && existing != content {
						t.Fatalf("duplicate output file %s from multiple proto files", key)
					}
					generated[key] = content
				}
			}
			// The real plugin rejects case-insensitive output collisions;
			// mirror it so a golden run cannot hide a conflicting package.
			if err := pluginutil.CheckOutputCollisions(generated); err != nil {
				t.Fatalf("output collision: %v", err)
			}
			formatted, err := testutil.FormatGoldenFiles("java", generated)
			if err != nil {
				t.Fatalf("format golden: %v", err)
			}
			for key, content := range formatted {
				expected, err := testutil.ReadExpected("java", dump, key)
				if err != nil {
					t.Fatalf("read expected %s/%s: %v", dump, key, err)
				}
				if !testutil.GoldenEqual(content, expected) {
					t.Fatalf("mismatch for %s/%s", dump, key)
				}
			}
			root := filepath.Join(testutil.RepoRoot(), "plugin", "testdata", "java", dump)
			var expectedKeys []string
			err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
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
		})
	}
}

func TestJavaGoldenErrors(t *testing.T) {
	generator := javagen.NewGenerator()
	for _, dump := range javaErrorDumps {
		dump := dump
		t.Run(dump, func(t *testing.T) {
			ctx, err := testutil.CreateContext(dump)
			if err != nil {
				t.Fatalf("create context: %v", err)
			}
			for _, fd := range ctx.TargetDescriptors {
				_, err := generator.Generate(fd, ctx.Descriptors)
				if err == nil {
					t.Fatalf("expected error for %s", fd.Path())
				}
			}
		})
	}
}
