package goplugin_test

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jinganix/webpb/plugin/internal/pluginutil"
	"github.com/jinganix/webpb/plugin/internal/testutil"
	"github.com/jinganix/webpb/plugin/internal/tsgen"
)

var tsDumps = append(
	append(proto2Dumps(), "proto2_errors"),
	append(proto3Dumps(), "proto3_errors")...,
)

var tsErrorFiles = map[string][]string{
	"proto2_errors": {
		"DuplicatedExtendsFields.proto",
		"InvalidAliasReserve.proto",
		"AugmentFieldReserve.proto",
		"AugmentNotOpen.proto",
		"AugmentUnknownTarget.proto",
		"BadExtends.proto",
		"ExtendsTargetNotFound.proto",
		"BadClassOrInterface.proto",
	},
	"proto3_errors": {
		"DuplicatedExtendsFields.proto",
		"InvalidAliasReserve.proto",
		"AugmentFieldReserve.proto",
		"AugmentNotOpen.proto",
		"AugmentUnknownTarget.proto",
		"BadExtends.proto",
		"ExtendsTargetNotFound.proto",
		"BadClassOrInterface.proto",
	},
}

func TestTSGolden(t *testing.T) {
	generator := tsgen.NewGenerator()
	for _, dump := range tsDumps {
		dump := dump
		t.Run(dump, func(t *testing.T) {
			ctx, err := testutil.CreateContext(dump)
			if err != nil {
				t.Fatalf("create context: %v", err)
			}
			genCtx := tsgen.NewGeneratorContext(ctx.Descriptors, ctx.TargetDescriptors)
			files := map[string]string{}
			// Mirror the real plugin: a duplicate output name with different
			// content is an error, not a silent overwrite that hides a real
			// generation failure from the golden comparison.
			addOutput := func(name, content string) error {
				if existing, ok := files[name]; ok && existing != content {
					return fmt.Errorf("duplicate output file %s", name)
				}
				files[name] = content
				return nil
			}
			for _, fd := range tsgen.OrderTargetFiles(ctx.Descriptors, ctx.TargetDescriptors) {
				output, err := generator.Generate(genCtx, fd)
				if err != nil {
					if shouldExpectError(dump, fd.Path()) {
						continue
					}
					t.Fatalf("generate %s: %v", fd.Path(), err)
				}
				if output.MainTS != "" {
					// Mirror the real plugin: several files may share one
					// proto package, and their types merge into the single
					// {Package}.ts instead of the last file overwriting.
					name := tsgen.EffectivePackage(fd) + ".ts"
					if existing, ok := files[name]; ok {
						files[name] = tsgen.MergeTSMain(existing, output.MainTS)
					} else {
						files[name] = output.MainTS
					}
				}
				for name, content := range output.Extra {
					if err := addOutput(name, content); err != nil {
						t.Fatalf("add extra output: %v", err)
					}
				}
			}
			subFiles, err := (&tsgen.SubTypesGenerator{}).Generate(ctx.Descriptors, ctx.TargetDescriptors)
			if err != nil {
				t.Fatalf("generate subtypes: %v", err)
			}
			for k, v := range subFiles {
				if err := addOutput(k, v); err != nil {
					t.Fatalf("add subtype output: %v", err)
				}
			}
			fromFiles, err := (&tsgen.FromAliasGenerator{}).Generate(genCtx)
			if err != nil {
				if !isErrorDump(dump) {
					t.Fatalf("generate from alias: %v", err)
				}
			} else {
				for k, v := range fromFiles {
					if err := addOutput(k, v); err != nil {
						t.Fatalf("add fromAlias output: %v", err)
					}
				}
			}
			// The plugin rejects case-insensitive output collisions; the
			// golden harness must fail on the same request instead of
			// collapsing both files into one basename.
			if err := pluginutil.CheckOutputCollisions(files); err != nil {
				t.Fatalf("output collision: %v", err)
			}
			formatted := make(map[string]string, len(files))
			goldenNames := map[string]string{}
			for name, content := range files {
				key := path.Base(name)
				if existing, ok := goldenNames[key]; ok && existing != name {
					t.Fatalf("golden key %s collides for outputs %s and %s", key, existing, name)
				}
				goldenNames[key] = name
				formatted[key] = content
			}
			if !isErrorDump(dump) {
				var err error
				formatted, err = testutil.FormatGoldenFiles("ts", formatted)
				if err != nil {
					t.Fatalf("format golden: %v", err)
				}
			}
			for key, content := range formatted {
				expected, err := testutil.ReadExpected("ts", dump, key)
				if err != nil {
					if os.IsNotExist(err) {
						t.Fatalf("unexpected output without golden %s/%s", dump, key)
					}
					t.Fatalf("read expected %s/%s: %v", dump, key, err)
				}
				if !testutil.GoldenEqual(content, expected) {
					t.Fatalf("mismatch for %s/%s", dump, key)
				}
			}
			if !isErrorDump(dump) {
				dir := filepath.Join(testutil.RepoRoot(), "plugin", "testdata", "ts", dump)
				entries, err := os.ReadDir(dir)
				if err != nil {
					t.Fatalf("list expected %s: %v", dump, err)
				}
				for _, entry := range entries {
					if entry.IsDir() {
						continue
					}
					if _, ok := formatted[entry.Name()]; !ok {
						t.Fatalf("orphan golden without generator output %s/%s", dump, entry.Name())
					}
				}
			}
		})
	}
}

func shouldExpectError(dump, protoPath string) bool {
	for _, name := range tsErrorFiles[dump] {
		if strings.HasSuffix(protoPath, name) {
			return true
		}
	}
	return false
}
