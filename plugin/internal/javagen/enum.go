package javagen

import (
	"fmt"

	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// EnumGenerator generates Java enum classes.
type EnumGenerator struct {
	fileDescriptor protoreflect.FileDescriptor
	imports        *Imports
	webpbOpts      interface {
		GetAnnotation() []string
	}
	fileOpts interface {
		GetAnnotation() []string
	}
}

// NewEnumGenerator creates an enum generator.
func NewEnumGenerator(fd protoreflect.FileDescriptor) (*EnumGenerator, error) {
	lookup, err := GetLookup(fd)
	if err != nil {
		return nil, err
	}
	return &EnumGenerator{
		fileDescriptor: fd,
		imports:        NewImports(GetJavaPackage(fd), lookup, fd, nil),
		webpbOpts:      core.GetWebpbFileOpts(fd, core.HasFileJava).GetJava(),
		fileOpts:       core.GetFileOpts(fd, core.HasFileJava).GetJava(),
	}, nil
}

// Generate generates Java source for an enum.
func (g *EnumGenerator) Generate(enumDescriptor protoreflect.EnumDescriptor, tmpl string) (string, error) {
	if err := validateJavaIdentifier("type", string(enumDescriptor.Name())); err != nil {
		return "", err
	}
	values := enumDescriptor.Values()
	for i := 0; i < values.Len(); i++ {
		if err := validateJavaIdentifier("enum value", string(values.Get(i).Name())); err != nil {
			return "", err
		}
		// The generated enum declares a private value field; an enum
		// constant named value duplicates it.
		if string(values.Get(i).Name()) == "value" {
			return "", fmt.Errorf("invalid Java enum value name %q in %s: collides with generated field, rename the proto enum value", values.Get(i).Name(), enumDescriptor.FullName())
		}
	}
	engine, err := sharedJavaEngine()
	if err != nil {
		return "", err
	}
	annos, err := g.getAnnotations(enumDescriptor)
	if err != nil {
		return "", err
	}
	implements, err := g.getImplements(enumDescriptor)
	if err != nil {
		return "", err
	}
	data := map[string]any{
		"filename":   enumDescriptor.ParentFile().Path(),
		"package":    GetJavaPackage(g.fileDescriptor),
		"msgAnnos":   annos,
		"className":  string(enumDescriptor.Name()),
		"implements": implements,
		"enums":      g.getEnums(enumDescriptor),
		"valueCases": g.getValueCases(enumDescriptor),
		"valueType":  g.getValueType(enumDescriptor),
		"imports":    g.imports.ToList(),
	}
	content, err := engine.Process(tmpl, data)
	if err != nil {
		return "", err
	}
	return normalizeJavaTemplateOutput(content), nil
}

func (g *EnumGenerator) getValueType(enumDescriptor protoreflect.EnumDescriptor) string {
	if core.IsStringValue(enumDescriptor) {
		return "String"
	}
	return "Integer"
}

func (g *EnumGenerator) getAnnotations(enumDescriptor protoreflect.EnumDescriptor) ([]string, error) {
	var annos []string
	for _, src := range [][]string{
		g.webpbOpts.GetAnnotation(),
		g.fileOpts.GetAnnotation(),
		core.GetEnumOpts(enumDescriptor, core.HasEnumJava).GetJava().GetAnnotation(),
	} {
		for _, anno := range src {
			imported, err := g.imports.ImportAnnotation(anno)
			if err != nil {
				return nil, err
			}
			annos = append(annos, imported)
		}
	}
	return annos, nil
}

func (g *EnumGenerator) getImplements(enumDescriptor protoreflect.EnumDescriptor) ([]string, error) {
	enumOpts := core.GetEnumOpts(enumDescriptor, core.HasEnumJava).GetJava()
	valueType := g.getValueType(enumDescriptor)
	enumeration, err := g.imports.ImportClassOrInterface("Enumeration<" + valueType + ">")
	if err != nil {
		return nil, err
	}
	values := []string{enumeration}
	for _, impl := range enumOpts.GetImplements() {
		imported, err := g.imports.ImportClassOrInterface(impl)
		if err != nil {
			return nil, err
		}
		if implementsSelfPart(imported, string(enumDescriptor.Name())) {
			return nil, fmt.Errorf("enum %s implements itself (%s), remove the self-reference from implements", enumDescriptor.FullName(), impl)
		}
		values = append(values, imported)
	}
	return dedupeImplements(values), nil
}

func (g *EnumGenerator) getEnums(enumDescriptor protoreflect.EnumDescriptor) []map[string]string {
	var enums []map[string]string
	values := enumDescriptor.Values()
	for i := 0; i < values.Len(); i++ {
		descriptor := values.Get(i)
		enums = append(enums, map[string]string{
			"name":  string(descriptor.Name()),
			"value": g.getEnumValue(enumDescriptor, descriptor),
		})
	}
	return enums
}

// getValueCases returns one entry per distinct wire value for the
// fromValue switch. allow_alias enums declare several names for one
// number, and duplicate case labels are a Java compile error.
func (g *EnumGenerator) getValueCases(enumDescriptor protoreflect.EnumDescriptor) []map[string]string {
	seen := map[string]struct{}{}
	var cases []map[string]string
	for _, entry := range g.getEnums(enumDescriptor) {
		if _, ok := seen[entry["value"]]; ok {
			continue
		}
		seen[entry["value"]] = struct{}{}
		cases = append(cases, entry)
	}
	return cases
}

func (g *EnumGenerator) getEnumValue(enumDescriptor protoreflect.EnumDescriptor, descriptor protoreflect.EnumValueDescriptor) string {
	if value, ok := core.EnumValueString(descriptor); ok {
		return `"` + core.EscapeJavaStringContent(value) + `"`
	}
	if core.IsStringValue(enumDescriptor) {
		return `"` + string(descriptor.Name()) + `"`
	}
	return fmt.Sprintf("%d", int32(descriptor.Number()))
}
