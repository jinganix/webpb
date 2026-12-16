package javagen

import (
	"fmt"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// GetJavaPackage returns the java_package option for a descriptor's file.
func GetJavaPackage(descriptor protoreflect.Descriptor) string {
	return descriptor.ParentFile().Options().(*descriptorpb.FileOptions).GetJavaPackage()
}

// javaKeywords are Java keywords and literals that cannot be used as
// identifiers. Generated Java splices proto names verbatim, so a field or
// type named e.g. "class" would emit uncompilable source; reject it at
// codegen instead. Restricted identifiers (var, yield, record, sealed,
// permits) are legal field and enum-constant names, so they are not
// listed here; as type names they are rejected separately below.
var javaKeywords = map[string]struct{}{
	"abstract": {}, "assert": {}, "boolean": {}, "break": {}, "byte": {},
	"case": {}, "catch": {}, "char": {}, "class": {}, "const": {},
	"continue": {}, "default": {}, "do": {}, "double": {}, "else": {},
	"enum": {}, "extends": {}, "false": {}, "final": {}, "finally": {},
	"float": {}, "for": {}, "goto": {}, "if": {}, "implements": {},
	"import": {}, "instanceof": {}, "int": {}, "interface": {}, "long": {},
	"native": {}, "new": {}, "null": {}, "package": {}, "private": {},
	"protected": {}, "public": {}, "return": {}, "short": {}, "static": {},
	"super": {}, "switch": {}, "synchronized": {}, "this": {}, "throw": {},
	"throws": {}, "transient": {}, "true": {}, "try": {}, "void": {},
	"volatile": {}, "while": {}, "_": {},
}

// javaRestrictedTypeNames cannot be used as type declaration names
// since Java 14 ('record'/'yield'/'var'/'sealed'/'permits' not allowed
// here), even though they are legal identifiers elsewhere.
var javaRestrictedTypeNames = map[string]struct{}{
	"record": {}, "yield": {}, "var": {}, "sealed": {}, "permits": {},
}

var javaReservedTypeNames = map[string]struct{}{
	"WebpbMessage": {}, "WebpbMeta": {}, "WebpbSubValue": {}, "Enumeration": {},
	"String": {}, "Boolean": {}, "Integer": {}, "Long": {}, "Double": {}, "Float": {},
	"List": {}, "Map": {}, "Set": {}, "Collection": {},
	// Well-known-type fields render opaque as Object; a generated
	// class named Object would capture those references (and every
	// other unqualified Object in the package) instead of java.lang.Object.
	"Object": {},
}

func validateJavaIdentifier(kind, name string) error {
	if _, ok := javaKeywords[name]; ok {
		return fmt.Errorf("invalid Java %s name %q: Java keyword, rename the proto %s", kind, name, kind)
	}
	// Generated files single-type-import runtime types (WebpbMessage,
	// WebpbMeta, WebpbSubValue, Enumeration) and reference JDK types
	// (String constants in every message file, List/Map/Set/Collection
	// for repeated/map fields, boxed primitives). A generated type
	// with any of those simple names in the same package shadows or
	// duplicates the import and breaks compilation of the whole
	// package (e.g. a message named String makes every WEBPB_METHOD
	// constant in the package refer to the generated class).
	if kind == "type" {
		if _, ok := javaRestrictedTypeNames[name]; ok {
			return fmt.Errorf("invalid Java %s name %q: restricted identifier cannot be a Java type name, rename the proto %s", kind, name, kind)
		}
		if _, ok := javaReservedTypeNames[name]; ok {
			return fmt.Errorf("invalid Java %s name %q: collides with a generated runtime/JDK import, rename the proto %s", kind, name, kind)
		}
	}
	return nil
}
