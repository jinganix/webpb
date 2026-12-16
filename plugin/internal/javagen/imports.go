package javagen

import (
	"fmt"
	"sort"
	"strings"

	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Imports manages Java import statements.
type Imports struct {
	javaPackage string
	imported    []ImportPath
	lookup      []ImportPath
	mapper      *ImportMapper
	rootFd      protoreflect.FileDescriptor
	allFiles    []protoreflect.FileDescriptor
	// localRefs are simple names already referenced as same-package types
	// in this file; a later cross-package import of the same simple name
	// must fall back to a fully-qualified name, because a single-type-
	// import shadows the same-package type in this compilation unit.
	localRefs map[string]struct{}
	// nestedNames are simple names of types nested inside a message
	// in the root file. A member type shadows same-package types and
	// single-type imports throughout the enclosing class body, so a
	// bare reference to an unrelated type with the same simple name
	// would silently resolve to the nested declaration; such
	// references must be fully qualified instead.
	nestedNames map[string]struct{}
}

// NewImports creates an Imports instance.
func NewImports(
	javaPackage string,
	lookup []ImportPath,
	rootFd protoreflect.FileDescriptor,
	allFiles []protoreflect.FileDescriptor,
) *Imports {
	return &Imports{
		javaPackage: javaPackage,
		lookup:      lookup,
		mapper:      NewImportMapper(),
		rootFd:      rootFd,
		allFiles:    allFiles,
	}
}

// GetLookup builds lookup paths for a file descriptor.
func GetLookup(fd protoreflect.FileDescriptor) ([]ImportPath, error) {
	if fd == nil {
		var lookup []ImportPath
		for _, path := range []string{
			"java.lang.Comparable",
			"java.lang.Deprecated",
			"java.lang.Documented",
			"java.lang.FunctionalInterface",
			"java.lang.Inherited",
			"java.lang.Iterable",
			"java.lang.Override",
			"java.lang.Repeatable",
			"java.lang.Retention",
			"java.lang.SafeVarargs",
			"java.lang.SuppressWarnings",
			"java.lang.Target",
			"java.lang.Boolean",
			"java.lang.Double",
			"java.lang.Float",
			"java.lang.Integer",
			"java.lang.Long",
			"java.lang.String",
			"java.util.Collection",
			"java.util.List",
			"java.util.Map",
			"java.util.Set",
			core.RuntimePackage + ".WebpbMessage",
			core.RuntimePackage + ".WebpbMeta",
			core.RuntimePackage + ".WebpbSubValue",
			core.RuntimePackage + ".common.InQuery",
			core.RuntimePackage + ".enumeration.Enumeration",
		} {
			importPath, err := NewImportPath(path)
			if err != nil {
				return nil, err
			}
			lookup = append(lookup, importPath)
		}
		return lookup, nil
	}
	var paths []string
	paths = append(paths,
		"java.lang.Comparable",
		"java.lang.Deprecated",
		"java.lang.Documented",
		"java.lang.FunctionalInterface",
		"java.lang.Inherited",
		"java.lang.Iterable",
		"java.lang.Override",
		"java.lang.Repeatable",
		"java.lang.Retention",
		"java.lang.SafeVarargs",
		"java.lang.SuppressWarnings",
		"java.lang.Target",
		"java.lang.Boolean",
		"java.lang.Double",
		"java.lang.Float",
		"java.lang.Integer",
		"java.lang.Long",
		"java.lang.String",
		"java.util.Collection",
		"java.util.List",
		"java.util.Map",
		"java.util.Set",
		core.RuntimePackage+".WebpbMessage",
		core.RuntimePackage+".WebpbMeta",
		core.RuntimePackage+".WebpbSubValue",
		core.RuntimePackage+".common.InQuery",
		core.RuntimePackage+".enumeration.Enumeration",
	)
	paths = append(paths, core.GetWebpbFileOpts(fd, core.HasFileJava).GetJava().GetImport()...)
	paths = append(paths, core.GetFileOpts(fd, core.HasFileJava).GetJava().GetImport()...)
	for _, d := range core.ResolveTopLevelTypes(fd) {
		pkg := GetJavaPackage(d)
		if pkg == "" {
			paths = append(paths, string(d.Name()))
		} else {
			paths = append(paths, pkg+"."+string(d.Name()))
		}
	}
	seen := map[string]struct{}{}
	var lookup []ImportPath
	for _, path := range paths {
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		importPath, err := NewImportPath(path)
		if err != nil {
			return nil, err
		}
		lookup = append(lookup, importPath)
	}
	sort.Slice(lookup, func(i, j int) bool {
		return len(lookup[i].path) > len(lookup[j].path)
	})
	return lookup, nil
}

// ImportAnnotation imports types referenced in an annotation string.
func (i *Imports) ImportAnnotation(str string) (string, error) {
	parser := &annotationParser{imports: i}
	return parser.parseAnnotation(str)
}

// ImportClassOrInterface imports types referenced in a class or interface type string.
func (i *Imports) ImportClassOrInterface(str string) (string, error) {
	parser := &typeParser{imports: i}
	return parser.parseClassOrInterfaceType(str)
}

// ImportGenericDescriptor imports a message or enum descriptor type.
func (i *Imports) ImportGenericDescriptor(descriptor protoreflect.Descriptor) (string, error) {
	if descriptor == nil {
		return "", fmt.Errorf("Bad class or interface: <nil>")
	}
	fd := descriptor.ParentFile()
	if fd == nil {
		fd = core.ResolveDescriptorFile(i.rootFd, descriptor)
	}
	if fd == nil {
		// Augment fields may be typed by a file outside the augmented file's import closure.
		fd = core.ResolveDeclaringFile(i.allFiles, descriptor)
	}
	if fd == nil {
		return i.ImportClassOrInterface(string(descriptor.Name()))
	}
	packageName := string(fd.Package())
	relative := string(descriptor.FullName())
	// Only strip a declared proto package. With no package, packageName+"."
	// is just ".": replacing its first occurrence turned the nested type
	// Outer.Inner into OuterInner, which javac cannot resolve.
	if packageName != "" {
		relative = strings.TrimPrefix(relative, packageName+".")
	}
	prefix := ""
	if pkg := GetJavaPackage(fd); pkg != "" {
		prefix = pkg + "."
	}
	fullPath := prefix + relative
	importPath := prefix + strings.Split(relative, ".")[0]
	return i.checkAndImport(fullPath, importPath, relative), nil
}

// ImportedQualifiedName returns the qualified name if imported.
func (i *Imports) ImportedQualifiedName(name string) string {
	for _, importPath := range i.imported {
		if rel := importPath.Relative(name); rel != "" {
			return importPath.Path()
		}
	}
	return name
}

func (i *Imports) importName(name string) (string, error) {
	for _, importPath := range i.lookup {
		if rel, ok := importPath.relative(name); ok {
			return i.checkAndImport(name, importPath.Path(), rel), nil
		}
	}
	return "", fmt.Errorf("No import path found for: %s", name)
}

func (i *Imports) nestedTypeNames() map[string]struct{} {
	if i.nestedNames != nil {
		return i.nestedNames
	}
	i.nestedNames = map[string]struct{}{}
	if i.rootFd == nil {
		return i.nestedNames
	}
	var walk func(m protoreflect.MessageDescriptor)
	walk = func(m protoreflect.MessageDescriptor) {
		for j := 0; j < m.Messages().Len(); j++ {
			nested := m.Messages().Get(j)
			i.nestedNames[string(nested.Name())] = struct{}{}
			walk(nested)
		}
		for j := 0; j < m.Enums().Len(); j++ {
			i.nestedNames[string(m.Enums().Get(j).Name())] = struct{}{}
		}
	}
	for j := 0; j < i.rootFd.Messages().Len(); j++ {
		walk(i.rootFd.Messages().Get(j))
	}
	return i.nestedNames
}

func (i *Imports) checkAndImport(fullPath, importPath, relative string) string {
	mapped := i.mapper.Map(importPath)
	importPackage := mapped
	if idx := strings.LastIndex(mapped, "."); idx >= 0 {
		importPackage = mapped[:idx]
	}
	identifier := strings.Split(relative, ".")[0]
	if _, shadowed := i.nestedTypeNames()[identifier]; shadowed {
		base := mapped
		if base == "" {
			base = importPath
		}
		if strings.Contains(base, ".") {
			return base + relative[len(identifier):]
		}
	}
	if importPackage == i.javaPackage || importPackage == importPath {
		// Same-package reference stays bare only while no cross-package
		// import binds this simple name in this file; once one does, the
		// bare name would silently resolve to the imported type.
		for _, imported := range i.imported {
			if imported.Identifier() == identifier && imported.Path() != mapped {
				return i.mapper.Map(fullPath)
			}
		}
		if i.localRefs == nil {
			i.localRefs = map[string]struct{}{}
		}
		i.localRefs[identifier] = struct{}{}
		return relative
	}
	for _, imported := range i.imported {
		if imported.Path() != mapped && imported.Identifier() == identifier {
			return i.mapper.Map(fullPath)
		}
	}
	if _, isLocal := i.localRefs[identifier]; isLocal {
		return i.mapper.Map(fullPath)
	}
	if !i.containsImport(mapped) {
		i.imported = append(i.imported, ImportPath{path: mapped, identifier: identifierFromPath(mapped)})
	}
	return relative
}

func identifierFromPath(path string) string {
	if i := strings.LastIndex(path, "."); i >= 0 {
		return path[i+1:]
	}
	return path
}

func (i *Imports) containsImport(path string) bool {
	for _, imported := range i.imported {
		if imported.Path() == path {
			return true
		}
	}
	return false
}

// ToList returns sorted import statements.
func (i *Imports) ToList() []string {
	seen := map[string]struct{}{}
	var out []string
	for _, e := range i.imported {
		mapped := i.mapper.Map(e.Path())
		if mapped == "" {
			continue
		}
		if _, ok := seen[mapped]; ok {
			continue
		}
		seen[mapped] = struct{}{}
		out = append(out, mapped)
	}
	sort.Strings(out)
	return out
}
