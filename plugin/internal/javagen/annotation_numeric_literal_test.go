package javagen

import (
	"strings"
	"testing"
)

// Annotation elements may be Java floating-point literals in scientific
// notation (custom annotation with a double element, e.g.
// `@Rate(1.5e3)`). isJavaNumericLiteral rejected the exponent, so the
// value fell through to the type-reference path (it contains '.') and
// generation failed with "No import path found for: 1.5e3".
func TestParseAnnotationWithScientificNotationLiterals(t *testing.T) {
	lookup, err := GetLookup(nil)
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	for _, path := range []string{
		"com.example.Rate",
		"com.example.Threshold",
	} {
		importPath, err := NewImportPath(path)
		if err != nil {
			t.Fatalf("import path: %v", err)
		}
		lookup = append(lookup, importPath)
	}
	imports := NewImports("test", lookup, nil, nil)
	parser := &annotationParser{imports: imports}
	for _, input := range []string{
		"@Rate(1.5e3)",
		"@Rate(-1.5E-3)",
		"@Rate(2e10)",
		"@Threshold(value = 0.25e-2)",
		"@Rate(.5)",
		"@Rate(5.)",
	} {
		out, err := parser.parseAnnotation(input)
		if err != nil {
			t.Fatalf("parse %q: %v", input, err)
		}
		if !strings.Contains(out, "(") {
			t.Fatalf("parse %q: unexpected output %q", input, out)
		}
	}
}

func TestIsJavaNumericLiteralScientificForms(t *testing.T) {
	for _, value := range []string{"1.5e3", "-1.5E-3", "2e10", "0.25e-2", ".5", "5.", "1_000", "0x1F", "42L", "1.5f"} {
		if !isJavaNumericLiteral(value) {
			t.Fatalf("isJavaNumericLiteral(%q) = false, want true", value)
		}
	}
	for _, value := range []string{"Foo.BAR", "1.5e", "e10", "1ee2", ""} {
		if isJavaNumericLiteral(value) {
			t.Fatalf("isJavaNumericLiteral(%q) = true, want false", value)
		}
	}
}
