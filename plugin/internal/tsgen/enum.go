package tsgen

import (
	"fmt"
	"strings"
	"unicode"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	enumEmitModeTS      = "ts"
	enumEmitModeJsDts   = "js_dts"
	enumEmitModeTsAndJs = "ts_and_js_dts"
)

// EnumOutputs holds generated enum artifacts.
type EnumOutputs struct {
	InlineTS string
	DTS      string
	JS       string
}

// EnumGenerator generates TypeScript enums.
type EnumGenerator struct {
	webpbOpts   *webpb.TsFileOpts
	fileOpts    *webpb.TsFileOpts
	stringValue bool
	// packageNames holds lowercased EffectivePackage names of every
	// file in the request (set by Generator.Generate from the
	// context). A js_dts enum whose name case-insensitively equals
	// any package name would emit {Enum}.d.ts next to {pkg}.ts: on
	// case-insensitive filesystems the shim's "./{Enum}" import
	// resolves to the package file itself (TS2303/TS1261), so such
	// enums fall back to inline emission.
	packageNames map[string]struct{}
	// splitFileName is the base name of the emitted .d.ts/.js pair. It
	// differs from className only when another package declares an enum
	// with the same name in the same request.
	splitFileName string
}

func (g *EnumGenerator) packageNameClash(descriptor protoreflect.EnumDescriptor) bool {
	if len(g.packageNames) == 0 {
		return false
	}
	_, ok := g.packageNames[strings.ToLower(string(descriptor.Name()))]
	return ok
}

// NewEnumGenerator creates an enum generator.
func NewEnumGenerator(fd protoreflect.FileDescriptor) *EnumGenerator {
	return &EnumGenerator{
		webpbOpts: core.GetWebpbFileOpts(fd, core.HasFileTs).GetTs(),
		fileOpts:  core.GetFileOpts(fd, core.HasFileTs).GetTs(),
	}
}

// Generate generates inline TypeScript source for an enum.
func (g *EnumGenerator) Generate(descriptor protoreflect.EnumDescriptor) (string, error) {
	outputs, err := g.GenerateOutputs(descriptor)
	if err != nil {
		return "", err
	}
	return outputs.InlineTS, nil
}

// validateTsEnumValues rejects enum members the TS runtime objects
// cannot represent: __proto__ in an enum or ByName object literal sets
// the prototype instead of creating the member.
func validateTsEnumValues(descriptor protoreflect.EnumDescriptor) error {
	values := descriptor.Values()
	for i := 0; i < values.Len(); i++ {
		if string(values.Get(i).Name()) == "__proto__" {
			return fmt.Errorf("invalid TypeScript enum value name %q in %s: collides with Object prototype, rename the proto enum value", values.Get(i).Name(), descriptor.FullName())
		}
	}
	return nil
}

// GenerateOutputs generates inline TS and optional js_dts split files.
func (g *EnumGenerator) GenerateOutputs(descriptor protoreflect.EnumDescriptor) (EnumOutputs, error) {
	if err := validateTsTypeName(string(descriptor.Name())); err != nil {
		return EnumOutputs{}, err
	}
	if err := g.validateEmitMode(descriptor); err != nil {
		return EnumOutputs{}, err
	}
	if err := validateTsEnumValues(descriptor); err != nil {
		return EnumOutputs{}, err
	}
	engine, err := sharedTSEngine()
	if err != nil {
		return EnumOutputs{}, err
	}
	g.stringValue = core.IsStringValue(descriptor)
	data := g.enumTemplateData(descriptor)
	var outputs EnumOutputs
	mode := g.emitMode(descriptor)
	if mode == enumEmitModeTS {
		inline, err := engine.Process("enum", data)
		if err != nil {
			return EnumOutputs{}, err
		}
		outputs.InlineTS = inline
	}
	if mode == enumEmitModeJsDts || mode == enumEmitModeTsAndJs {
		dts, err := engine.Process("enum.d.ts", data)
		if err != nil {
			return EnumOutputs{}, err
		}
		js, err := engine.Process("enum.js", data)
		if err != nil {
			return EnumOutputs{}, err
		}
		outputs.DTS = dts
		outputs.JS = js
	}
	return outputs, nil
}

// GenerateShim generates a package-level re-export shim for js_dts enums.
func (g *EnumGenerator) GenerateShim(descriptor protoreflect.EnumDescriptor) (string, error) {
	if err := g.validateEmitMode(descriptor); err != nil {
		return "", err
	}
	if !g.usesJsDts(descriptor) {
		return "", nil
	}
	engine, err := sharedTSEngine()
	if err != nil {
		return "", err
	}
	g.stringValue = core.IsStringValue(descriptor)
	data := g.enumTemplateData(descriptor)
	return engine.Process("enum.shim", data)
}

// UsesJsDts reports whether an enum is emitted as split .js + .d.ts files.
func (g *EnumGenerator) UsesJsDts(descriptor protoreflect.EnumDescriptor) bool {
	return g.usesJsDts(descriptor)
}

// EnumUsesJsDts reports whether an enum is emitted as .js + .d.ts files.
func EnumUsesJsDts(fd protoreflect.FileDescriptor, descriptor protoreflect.EnumDescriptor) bool {
	return NewEnumGenerator(fd).usesJsDts(descriptor)
}

func (g *EnumGenerator) usesJsDts(descriptor protoreflect.EnumDescriptor) bool {
	if g.packageNameClash(descriptor) {
		return false
	}
	mode := g.emitMode(descriptor)
	return mode == enumEmitModeJsDts || mode == enumEmitModeTsAndJs
}

func (g *EnumGenerator) enumTemplateData(descriptor protoreflect.EnumDescriptor) map[string]any {
	constEnum := g.isDefaultConstEnum(descriptor)
	primaryKeyword := "enum"
	aliasKeyword := "const enum"
	aliasPrefix := "Const"
	if constEnum {
		primaryKeyword = "const enum"
		aliasKeyword = "enum"
		aliasPrefix = "Enum"
	}
	enums := g.getEnums(descriptor)
	// ByValue is keyed by wire value: allow_alias enums share one value
	// across names, and duplicate keys are a TS2300 error in the .d.ts
	// type literal (first name wins, matching generated fromValue).
	seenValues := map[string]struct{}{}
	byValueEnums := make([]map[string]string, 0, len(enums))
	for _, entry := range enums {
		if _, ok := seenValues[entry["value"]]; ok {
			continue
		}
		seenValues[entry["value"]] = struct{}{}
		byValueEnums = append(byValueEnums, entry)
	}
	fileName := g.splitFileName
	if fileName == "" {
		fileName = string(descriptor.Name())
	}
	return map[string]any{
		"className":      string(descriptor.Name()),
		"fileName":       fileName,
		"enums":          enums,
		"byValueEnums":   byValueEnums,
		"primaryKeyword": primaryKeyword,
		"aliasKeyword":   aliasKeyword,
		"aliasPrefix":    aliasPrefix,
		"autoAlias":      g.isEnumAutoAlias(descriptor),
		"valuesLiteral":  g.isEnumValuesLiteral(descriptor),
		"stringValue":    core.IsStringValue(descriptor),
		"byName":         g.isEnumByName(descriptor),
		"byValue":        g.isEnumByValue(descriptor),
		"helpers":        g.isEnumHelpers(descriptor),
		"helperPrefix":   enumHelperPrefix(string(descriptor.Name())),
	}
}

func (g *EnumGenerator) enumTs(descriptor protoreflect.EnumDescriptor) *webpb.TsEnumOpts {
	return core.GetEnumOpts(descriptor, core.HasEnumTs).GetTs()
}

// validateEmitMode rejects enum_emit_mode values outside the
// documented set instead of silently falling back to inline ts
// emission (a typo like "js-dts" would otherwise produce the
// const-enum inline shape the user explicitly opted out of).
func (g *EnumGenerator) validateEmitMode(descriptor protoreflect.EnumDescriptor) error {
	mode := g.resolveString(
		descriptor,
		func(o *webpb.TsEnumOpts) *string { return o.EnumEmitMode },
		func(o *webpb.TsFileOpts) *string { return o.EnumEmitMode },
		"",
	)
	switch mode {
	case "", enumEmitModeTS, enumEmitModeJsDts, enumEmitModeTsAndJs:
		return nil
	default:
		return fmt.Errorf("invalid enum_emit_mode %q for %s: must be one of ts, js_dts, ts_and_js_dts", mode, descriptor.FullName())
	}
}

func (g *EnumGenerator) emitMode(descriptor protoreflect.EnumDescriptor) string {
	mode := g.resolveString(
		descriptor,
		func(o *webpb.TsEnumOpts) *string { return o.EnumEmitMode },
		func(o *webpb.TsFileOpts) *string { return o.EnumEmitMode },
		enumEmitModeTS,
	)
	switch mode {
	case enumEmitModeJsDts, enumEmitModeTsAndJs:
		// An enum named like its package would make the
		// {Package}.ts shim re-export from "./{EnumName}", which
		// resolves to the shim itself (TS2303 circular import).
		// The comparison is case-insensitive: package "kind" with
		// enum Kind collides the same way on case-insensitive
		// filesystems (and TS1261 rejects the pair anywhere).
		// Fall back to inline emission in the package file.
		if g.packageNameClash(descriptor) {
			return enumEmitModeTS
		}
		if pf := descriptor.ParentFile(); pf != nil && strings.EqualFold(string(descriptor.Name()), EffectivePackage(pf)) {
			return enumEmitModeTS
		}
		return mode
	default:
		return enumEmitModeTS
	}
}

func (g *EnumGenerator) resolveString(
	descriptor protoreflect.EnumDescriptor,
	fromEnum func(*webpb.TsEnumOpts) *string,
	fromFile func(*webpb.TsFileOpts) *string,
	def string,
) string {
	if enumTs := g.enumTs(descriptor); enumTs != nil {
		if v := fromEnum(enumTs); v != nil && strings.TrimSpace(*v) != "" {
			return strings.TrimSpace(*v)
		}
	}
	if g.fileOpts != nil {
		if v := fromFile(g.fileOpts); v != nil && strings.TrimSpace(*v) != "" {
			return strings.TrimSpace(*v)
		}
	}
	if g.webpbOpts != nil {
		if v := fromFile(g.webpbOpts); v != nil && strings.TrimSpace(*v) != "" {
			return strings.TrimSpace(*v)
		}
	}
	return def
}

// resolveBool resolves a tri-state option by cascading enum -> file -> webpb options,
// falling back to def when unset at every level.
func (g *EnumGenerator) resolveBool(
	descriptor protoreflect.EnumDescriptor,
	fromEnum func(*webpb.TsEnumOpts) *bool,
	fromFile func(*webpb.TsFileOpts) *bool,
	def bool,
) bool {
	if enumTs := g.enumTs(descriptor); enumTs != nil {
		if v := fromEnum(enumTs); v != nil {
			return *v
		}
	}
	if g.fileOpts != nil {
		if v := fromFile(g.fileOpts); v != nil {
			return *v
		}
	}
	if g.webpbOpts != nil {
		if v := fromFile(g.webpbOpts); v != nil {
			return *v
		}
	}
	return def
}

func (g *EnumGenerator) isDefaultConstEnum(descriptor protoreflect.EnumDescriptor) bool {
	return g.resolveBool(
		descriptor,
		func(o *webpb.TsEnumOpts) *bool { return o.DefaultConstEnum },
		func(o *webpb.TsFileOpts) *bool { return o.DefaultConstEnum },
		false,
	)
}

func (g *EnumGenerator) isEnumAutoAlias(descriptor protoreflect.EnumDescriptor) bool {
	return g.resolveBool(
		descriptor,
		func(o *webpb.TsEnumOpts) *bool { return o.EnumAutoAlias },
		func(o *webpb.TsFileOpts) *bool { return o.EnumAutoAlias },
		true,
	)
}

func (g *EnumGenerator) isEnumValuesLiteral(descriptor protoreflect.EnumDescriptor) bool {
	return g.resolveBool(
		descriptor,
		func(o *webpb.TsEnumOpts) *bool { return o.EnumValuesLiteral },
		func(o *webpb.TsFileOpts) *bool { return o.EnumValuesLiteral },
		false,
	)
}

func (g *EnumGenerator) isEnumByName(descriptor protoreflect.EnumDescriptor) bool {
	return g.resolveBool(
		descriptor,
		func(o *webpb.TsEnumOpts) *bool { return o.EnumByName },
		func(o *webpb.TsFileOpts) *bool { return o.EnumByName },
		false,
	)
}

func (g *EnumGenerator) isEnumByValue(descriptor protoreflect.EnumDescriptor) bool {
	return g.resolveBool(
		descriptor,
		func(o *webpb.TsEnumOpts) *bool { return o.EnumByValue },
		func(o *webpb.TsFileOpts) *bool { return o.EnumByValue },
		false,
	)
}

func (g *EnumGenerator) isEnumHelpers(descriptor protoreflect.EnumDescriptor) bool {
	return g.resolveBool(
		descriptor,
		func(o *webpb.TsEnumOpts) *bool { return o.EnumHelpers },
		func(o *webpb.TsFileOpts) *bool { return o.EnumHelpers },
		false,
	)
}

func enumHelperPrefix(className string) string {
	if className == "" {
		return ""
	}
	runes := []rune(className)
	runes[0] = unicode.ToLower(runes[0])
	return string(runes)
}

func (g *EnumGenerator) getEnums(enumDescriptor protoreflect.EnumDescriptor) []map[string]string {
	var enums []map[string]string
	values := enumDescriptor.Values()
	for i := 0; i < values.Len(); i++ {
		descriptor := values.Get(i)
		value := g.getEnumValue(descriptor)
		enums = append(enums, map[string]string{
			"name":  string(descriptor.Name()),
			"value": value,
			"key":   enumByValueKey(value),
		})
	}
	return enums
}

func (g *EnumGenerator) getEnumValue(descriptor protoreflect.EnumValueDescriptor) string {
	if value, ok := core.EnumValueString(descriptor); ok {
		return `"` + escapeTsStringContent(value) + `"`
	}
	if g.stringValue {
		return `"` + string(descriptor.Name()) + `"`
	}
	return fmt.Sprintf("%d", int32(descriptor.Number()))
}

// enumByValueKey renders the object-literal key for a ByValue entry. A
// negative numeric value cannot stand unquoted (`-1: "NEG"` is a syntax
// error in JS/TS), so it is quoted; lookups by the numeric value coerce
// to the same string key, matching positive values. A quoted
// "__proto__" custom string value must be a computed key: a plain
// literal __proto__ entry creates no own property in JS, so the
// reverse lookup would return Object.prototype instead of the name.
func enumByValueKey(value string) string {
	if value == `"__proto__"` {
		return `["__proto__"]`
	}
	if strings.HasPrefix(value, "-") {
		return `"` + value + `"`
	}
	return value
}

func wrapEnumSplitFile(protoPath, body string) string {
	content := "// Code generated by Webpb compiler, do not edit.\n" +
		"// https://github.com/jinganix/webpb\n" +
		"// " + protoPath + "\n\n" +
		body
	return normalizeTsTemplateOutput(content)
}
