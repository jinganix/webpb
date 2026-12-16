package tsgen

import (
	"fmt"
	"strings"
)

// tsReservedTypeNames are words that cannot be used as TS type names.
// Generated TS splices proto type names verbatim, so rejecting them at
// codegen beats emitting uncompilable source.
var tsReservedTypeNames = map[string]struct{}{
	"abstract": {}, "break": {}, "byte": {}, "case": {},
	"catch": {}, "char": {}, "class": {}, "const": {}, "continue": {},
	"debugger": {}, "default": {}, "delete": {}, "do": {}, "double": {},
	"else": {}, "enum": {}, "export": {}, "extends": {}, "false": {},
	"final": {}, "finally": {}, "float": {}, "for": {}, "function": {},
	"goto": {}, "if": {}, "implements": {}, "in": {}, "instanceof": {},
	"int": {}, "interface": {}, "let": {}, "long": {}, "namespace": {},
	"native": {}, "new": {}, "null": {}, "package": {}, "private": {},
	"protected": {}, "public": {}, "return": {}, "short": {}, "static": {},
	"super": {}, "switch": {}, "synchronized": {}, "this": {}, "throw": {},
	"throws": {}, "transient": {}, "true": {}, "try": {}, "type": {},
	"typeof": {}, "var": {}, "void": {}, "volatile": {}, "while": {},
	"with": {}, "yield": {}, "declare": {},
	// Primitive type names: TS rejects `class string {}` / `enum any {}`
	// with TS2414 (class name cannot be a primitive type name).
	"string": {}, "number": {}, "boolean": {}, "any": {}, "unknown": {},
	"object": {}, "symbol": {}, "bigint": {}, "undefined": {}, "never": {},
	// Globals the generated code itself references: map fields render
	// as Record<K, V> and bytes fields as Uint8Array, so a generated
	// class with either name shadows the utility/global type in its
	// own module (TS2315: Type 'Record' is not generic).
	"Record": {}, "Uint8Array": {},
	// A class named Object shadows the global Object utility in its
	// module; keep it reserved so generated modules never depend on
	// unshadowed globals by simple name.
	"Object": {},
}

func validateTsTypeName(name string) error {
	if name == "Webpb" {
		return fmt.Errorf("invalid TypeScript type name %q: collides with the generated webpb runtime import, rename the proto type", name)
	}
	if _, ok := tsReservedTypeNames[name]; ok {
		return fmt.Errorf("invalid TypeScript type name %q: reserved word, rename the proto type", name)
	}
	return nil
}

// ToInterfaceName converts a type name to an interface name with an I prefix.
func ToInterfaceName(name string) string {
	if name == "" {
		return name
	}
	idx := strings.LastIndex(name, ".")
	if idx < 0 {
		return "I" + name
	}
	return name[:idx] + ".I" + name[idx+1:]
}
