package tsgen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// FromAliasGenerator generates fromAlias registration files.
type FromAliasGenerator struct{}

// Generate generates FromAlias files.
func (g *FromAliasGenerator) Generate(ctx *GeneratorContext) (map[string]string, error) {
	engine, err := sharedTSEngine()
	if err != nil {
		return nil, err
	}
	fileMap := map[string]string{}
	seenSimple := map[string]string{}
	for baseType, descriptors := range ctx.SubTypes {
		simple := simpleTypeName(baseType)
		if existing, ok := seenSimple[simple]; ok && existing != baseType {
			return nil, fmt.Errorf("duplicate subtype output file %sFromAlias.ts for bases %s and %s: rename one base type", simple, existing, baseType)
		}
		seenSimple[simple] = baseType
		content, err := g.genContent(engine, ctx, baseType, descriptors)
		if err != nil {
			return nil, err
		}
		fileMap[simple+"FromAlias.ts"] = content
	}
	return fileMap, nil
}

func (g *FromAliasGenerator) genContent(engine interface {
	Process(string, map[string]any) (string, error)
}, ctx *GeneratorContext, baseType string, descriptors []protoreflect.MessageDescriptor) (string, error) {
	imports := NewEmptyImports()
	imports.SetTypePackages(buildTypePackages(ctx.AllDescriptors))
	baseDescriptor := ctx.BaseTypes[baseType]
	if baseDescriptor == nil {
		// A subtype may extend a base declared in an imported proto that is
		// not itself a generation target (the Go generator registers into
		// the base's package the same way). ctx.BaseTypes only walks target
		// files, so generating just the subtype's file failed with "Base type
		// not found" even though the base is in the request's full descriptor
		// set. Resolve it there before giving up.
		if resolved := core.FindMessageDescriptor(ctx.AllDescriptors, protoreflect.FullName(baseType)); resolved != nil {
			baseDescriptor = resolved
		}
	}
	if baseDescriptor == nil {
		return "", fmt.Errorf("Base type not found: %s", baseType)
	}
	baseTypeRef := imports.ImportType(string(baseDescriptor.FullName()))
	// The discriminator enum (when the sub_type field is one) decides
	// which sub_values resolve to wire keys: a value from the
	// discriminator enum registers by number/name (or string wire
	// value), while a value from any other enum keeps its raw text as
	// the dedupe key, mirroring the Go generator's
	// subtypeDiscriminatorKeys. Resolving every enum numerically
	// would reject the cross-enum registrations generation has
	// always accepted (golden proto3_message_extends).
	discEnum := ""
	prop := core.GetMessageOpts(baseDescriptor, core.HasMessageOpt).GetOpt().GetSubType()
	for _, field := range core.GetAllFields(ctx.AllDescriptors, baseDescriptor) {
		if string(field.Name()) == prop && core.IsEnum(field) {
			discEnum = string(field.Enum().FullName())
			break
		}
	}
	var assignmentLines []string
	seenSubValues := map[string]string{}
	for _, descriptor := range descriptors {
		name := imports.ImportType(string(descriptor.FullName()))
		for _, subValue := range g.getSubValues(imports, descriptor, discEnum) {
			// Two subtypes claiming one discriminator value would leave
			// the second assignment silently overwriting the first in the
			// generated fromAliases record; reject like duplicate fields.
			// The check runs on the resolved registry key, not the
			// emitted expression: allow_alias members KIND_A and
			// KIND_A_ALIAS share number 1, so Ref.KIND_A and
			// Ref.KIND_A_ALIAS are different expressions for one
			// runtime key and the second assignment overwrote the
			// first whenever their expressions differed (the Go
			// generator rejects the same shape).
			if existing, ok := seenSubValues[subValue.key]; ok && existing != name {
				return "", fmt.Errorf("duplicate sub_value %s for base %s: claimed by %s and %s, rename one subtype value", subValue.key, baseType, existing, name)
			}
			seenSubValues[subValue.key] = name
			assignmentLines = append(assignmentLines, fmt.Sprintf(
				"%s.fromAliases[%s] = %s.fromAlias;", baseTypeRef, subValue.expr, name))
		}
	}
	importLines := imports.ToList()
	data := map[string]any{
		"imports":     strings.Join(importLines, "\n"),
		"hasImports":  len(importLines) > 0,
		"assignments": strings.Join(assignmentLines, "\n"),
	}
	content, err := engine.Process("from.alias", data)
	if err != nil {
		return "", err
	}
	return normalizeTsTemplateOutput(content), nil
}

func simpleTypeName(fullName string) string {
	if idx := strings.LastIndex(fullName, "."); idx >= 0 {
		return fullName[idx+1:]
	}
	return fullName
}

// subValueRegistration is one fromAliases entry: expr is the emitted
// computed key expression, key is the resolved registry key it
// registers (the string the runtime lookup coerces to).
type subValueRegistration struct {
	expr string
	key  string
}

func (g *FromAliasGenerator) getSubValues(imports *Imports, descriptor protoreflect.MessageDescriptor, discEnum string) []subValueRegistration {
	var values []subValueRegistration
	for _, subValue := range core.GetMessageOpts(descriptor, core.HasMessageOpt).GetOpt().GetSubValues() {
		// A base with no enum discriminator carries the literal sub_value
		// string on the wire, as the Go registry and the Java
		// @WebpbSubValue annotation do. Resolving the name as an enum
		// member here registered its number/wire value instead, so
		// Base.fromAlias never dispatched alias-form data for those
		// subtypes (e.g. a string `kind` field with "Kind.A").
		if discEnum == "" {
			values = append(values, subValueRegistration{expr: `"` + escapeTsStringContent(subValue) + `"`, key: subValue})
			continue
		}
		if valueDescriptor := core.ResolveEnumValue([]protoreflect.FileDescriptor{descriptor.ParentFile()}, subValue); valueDescriptor != nil {
			if enum, ok := valueDescriptor.Parent().(protoreflect.EnumDescriptor); ok && string(enum.FullName()) == discEnum {
				name := string(valueDescriptor.Name())
				if wire, explicit := core.EnumValueString(valueDescriptor); explicit || core.IsStringValue(enum) {
					if !explicit {
						wire = name
					}
					values = append(values, subValueRegistration{
						expr: g.enumMemberExpr(imports, enum, valueDescriptor),
						key:  wire,
					})
					continue
				}
				// Numeric enums register under both the number and the
				// member name: the Go registry and the Java
				// @WebpbSubValue pair accept both wire forms (numbers
				// from webpb producers, names from protojson), while a
				// name-only lookup used to miss in TS and silently
				// fall back to the base message.
				numeric := strconv.FormatInt(int64(valueDescriptor.Number()), 10)
				values = append(values, subValueRegistration{
					expr: g.enumMemberExpr(imports, enum, valueDescriptor),
					key:  numeric,
				})
				if name != numeric {
					values = append(values, subValueRegistration{
						expr: `"` + escapeTsStringContent(name) + `"`,
						key:  name,
					})
				}
				continue
			}
			if enum, ok := valueDescriptor.Parent().(protoreflect.EnumDescriptor); ok {
				values = append(values, subValueRegistration{
					expr: g.enumMemberExpr(imports, enum, valueDescriptor),
					key:  subValue,
				})
				continue
			}
			values = append(values, subValueRegistration{expr: `"` + escapeTsStringContent(subValue) + `"`, key: subValue})
			continue
		}
		values = append(values, subValueRegistration{expr: `"` + escapeTsStringContent(subValue) + `"`, key: subValue})
	}
	return values
}

// enumMemberExpr renders the computed key expression for one enum
// discriminator value. js_dts enums have no runtime object in the
// package module (type-only re-export; the .js file carries only the
// Values arrays), so Ref.MEMBER would be a TS2339 at compile time and
// a TypeError at module load; emit the wire value as a literal key
// instead (numeric keys coerce to the same string the record lookup
// uses). Other enums import via the enum full name: ImportType cannot
// map a dotted-package value name ("ops.demo.Kind.KIND_A") to its
// module, so it fell back to a bogus "./ops" import.
func (g *FromAliasGenerator) enumMemberExpr(imports *Imports, enum protoreflect.EnumDescriptor, valueDescriptor protoreflect.EnumValueDescriptor) string {
	if EnumUsesJsDts(enum.ParentFile(), enum) {
		if wire, ok := core.EnumValueString(valueDescriptor); ok {
			return `"` + escapeTsStringContent(wire) + `"`
		}
		if core.IsStringValue(enum) {
			return `"` + escapeTsStringContent(string(valueDescriptor.Name())) + `"`
		}
		return `"` + strconv.FormatInt(int64(valueDescriptor.Number()), 10) + `"`
	}
	ref := imports.ImportType(string(enum.FullName()))
	return ref + "." + string(valueDescriptor.Name())
}
