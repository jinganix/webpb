package main

import (
	"testing"

	"github.com/jinganix/webpb/plugin/internal/pluginutil"
)

// Two generated files whose names differ only by case overwrite each
// other on macOS/Windows. The plugin must reject them instead of silently
// dropping one package's messages.
func TestCheckOutputNameCollisionsRejectsCaseVariants(t *testing.T) {
	files := map[string]string{
		"Foo.ts": "upper",
		"foo.ts": "lower",
	}
	if err := pluginutil.CheckOutputCollisions(files); err == nil {
		t.Fatal("expected case-only output name collision to be rejected")
	}
}

func TestCheckOutputNameCollisionsAllowsDistinctNames(t *testing.T) {
	files := map[string]string{
		"Foo.ts":    "upper",
		"Bar.ts":    "other",
		"Kind.d.ts": "enum",
		"Kind.js":   "enum values",
	}
	if err := pluginutil.CheckOutputCollisions(files); err != nil {
		t.Fatalf("distinct output names must be accepted: %v", err)
	}
}
