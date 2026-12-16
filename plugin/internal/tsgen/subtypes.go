package tsgen

import (
	"fmt"
	"strings"

	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// SubTypesGenerator generates subtype union files.
type SubTypesGenerator struct{}

// Generate generates SubTypeTypes files.
func (g *SubTypesGenerator) Generate(all, targets []protoreflect.FileDescriptor) (map[string]string, error) {
	engine, err := sharedTSEngine()
	if err != nil {
		return nil, err
	}
	extendsMap := map[string][]protoreflect.MessageDescriptor{}
	for _, fileDescriptor := range targets {
		// Walk nested messages too: a subtype may be nested inside another
		// message, matching GeneratorContext's registration walk.
		var walk func(descriptor protoreflect.MessageDescriptor)
		walk = func(descriptor protoreflect.MessageDescriptor) {
			opt := core.GetMessageOpts(descriptor, core.HasMessageOpt).GetOpt()
			if opt.GetExtends() != "" && len(opt.GetSubValues()) > 0 {
				key := opt.GetExtends()
				if resolved := resolveSubtypeBase(all, descriptor, opt.GetExtends()); resolved != nil {
					key = string(resolved.FullName())
				}
				extendsMap[key] = append(extendsMap[key], descriptor)
			}
			for i := 0; i < descriptor.Messages().Len(); i++ {
				walk(descriptor.Messages().Get(i))
			}
		}
		messages := fileDescriptor.Messages()
		for i := 0; i < messages.Len(); i++ {
			walk(messages.Get(i))
		}
	}
	fileMap := map[string]string{}
	seenSimple := map[string]string{}
	for typeName, descs := range extendsMap {
		simple := simpleTypeName(typeName)
		if existing, ok := seenSimple[simple]; ok && existing != typeName {
			return nil, fmt.Errorf("duplicate subtype output file %sTypes.ts for bases %s and %s: rename one base type", simple, existing, typeName)
		}
		seenSimple[simple] = typeName
		content, err := g.genContent(engine, simple, descs, all)
		if err != nil {
			return nil, err
		}
		fileMap[simple+"Types.ts"] = content
	}
	return fileMap, nil
}

func (g *SubTypesGenerator) genContent(engine interface {
	Process(string, map[string]any) (string, error)
}, typeName string, descriptors []protoreflect.MessageDescriptor, all []protoreflect.FileDescriptor) (string, error) {
	imports := NewEmptyImports()
	imports.SetTypePackages(buildTypePackages(all))
	var reexportLines []string
	var unionLines []string
	for _, descriptor := range descriptors {
		ifaceFull := ToInterfaceName(string(descriptor.FullName()))
		pkg := EffectivePackage(descriptor.ParentFile())
		ref := ifaceFull
		if pkg != "" {
			ref = imports.registerPackage(pkg) + "." + relativeTypeName(ifaceFull, pkg)
		}
		// Only top-level subtypes have a package-file-level interface
		// export to re-export; a nested subtype's interface lives inside
		// its parent's namespace, so `export type { ISub } from "./pkg"`
		// would not resolve. The union below references it correctly.
		if _, isTopLevel := descriptor.Parent().(protoreflect.FileDescriptor); isTopLevel {
			if idx := strings.LastIndex(ifaceFull, "."); idx >= 0 {
				module := ifaceFull[:idx]
				if pkg != "" {
					module = pkg
				}
				reexportLines = append(reexportLines, fmt.Sprintf(
					`export type { %s } from "./%s";`, ifaceFull[idx+1:], module))
			}
		}
		unionLines = append(unionLines, "  | "+ref)
	}
	importLines := imports.ToList()
	var headerParts []string
	if len(reexportLines) > 0 {
		headerParts = append(headerParts, strings.Join(reexportLines, "\n"))
	}
	if len(importLines) > 0 {
		headerParts = append(headerParts, strings.Join(importLines, "\n"))
	}
	data := map[string]any{
		"types_name": typeName + "Types",
		"header":     strings.Join(headerParts, "\n"),
		"union":      strings.Join(unionLines, "\n"),
		"hasHeader":  len(headerParts) > 0,
	}
	content, err := engine.Process("file.types", data)
	if err != nil {
		return "", err
	}
	return normalizeTsTemplateOutput(content), nil
}
