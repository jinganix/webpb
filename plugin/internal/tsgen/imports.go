package tsgen

import (
	"regexp"
	"sort"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// buildTypePackages maps every message/enum full name (including nested)
// to its proto package.
func buildTypePackages(files []protoreflect.FileDescriptor) map[string]string {
	out := map[string]string{}
	var walkMessage func(m protoreflect.MessageDescriptor, pkg string)
	walkMessage = func(m protoreflect.MessageDescriptor, pkg string) {
		out[string(m.FullName())] = pkg
		for i := 0; i < m.Enums().Len(); i++ {
			out[string(m.Enums().Get(i).FullName())] = pkg
		}
		for i := 0; i < m.Messages().Len(); i++ {
			walkMessage(m.Messages().Get(i), pkg)
		}
	}
	for _, fd := range files {
		if fd == nil {
			continue
		}
		pkg := EffectivePackage(fd)
		for i := 0; i < fd.Enums().Len(); i++ {
			out[string(fd.Enums().Get(i).FullName())] = pkg
		}
		for i := 0; i < fd.Messages().Len(); i++ {
			walkMessage(fd.Messages().Get(i), pkg)
		}
	}
	return out
}

var prefixPattern = regexp.MustCompile(`^([./]+)`)

// Imports manages TypeScript imports.
type Imports struct {
	imported     []ImportPath
	typeImports  []TypeImport
	packageName  string
	imports      []string
	lookup       []string
	jsDtsEnums   map[string]struct{}
	typePackages map[string]string
	// packageAliases assigns a request-wide unique namespace alias to
	// each proto package. Files of one package merge into a single TS
	// module; deducing aliases per file would bind the same name twice.
	packageAliases map[string]string
	// ambiguousEnums holds enum names declared in more than one package;
	// they must be namespace-qualified so merged files do not duplicate
	// a bare type-import binding.
	ambiguousEnums map[string]struct{}
	// locals are top-level names the target file itself declares; an
	// imported binding with the same name would duplicate the declaration
	// (TS2300), so imports must qualify instead of binding bare.
	locals map[string]struct{}
	// decoratorNames are class-validator import bindings already
	// emitted by AddRawImport callers; repeat fields reuse the same
	// binding instead of clashing with themselves via locals.
	decoratorNames map[string]struct{}
}

// SetLocals records the top-level names declared by the generated file.
func (i *Imports) SetLocals(names map[string]struct{}) {
	i.locals = names
}

// NewImports creates an Imports instance.
func NewImports(packageName string, imports, lookup []string, jsDtsEnums map[string]struct{}) *Imports {
	return NewImportsWithTypePackages(packageName, imports, lookup, jsDtsEnums, nil)
}

// NewImportsWithTypePackages creates an Imports instance that knows which
// proto package each type belongs to, so dotted packages (ops.demo)
// resolve to the "./ops.demo" module instead of "./ops".
func NewImportsWithTypePackages(packageName string, imports, lookup []string, jsDtsEnums map[string]struct{}, typePackages map[string]string) *Imports {
	if jsDtsEnums == nil {
		jsDtsEnums = map[string]struct{}{}
	}
	return &Imports{
		packageName:  packageName,
		imports:      append([]string{}, imports...),
		lookup:       append([]string{}, lookup...),
		jsDtsEnums:   jsDtsEnums,
		typePackages: typePackages,
	}
}

// SetTypePackages records type full name -> proto package mappings.
func (i *Imports) SetTypePackages(typePackages map[string]string) {
	i.typePackages = typePackages
}

// SetPackageAliases records request-wide unique namespace import aliases.
func (i *Imports) SetPackageAliases(aliases map[string]string) {
	i.packageAliases = aliases
}

// SetAmbiguousEnums records enum names that need namespace qualification.
func (i *Imports) SetAmbiguousEnums(names map[string]struct{}) {
	i.ambiguousEnums = names
}

// tsReservedImportAliases are words that cannot follow `import * as`.
// Proto package names are identifiers, so `package class;` is legal and
// produced `import * as class from "./class"`, a TS syntax error.
var tsReservedImportAliases = func() map[string]struct{} {
	words := "as asserts async await break case catch class const continue debugger declare default delete do dynamic else enum export extends false finally for from function get global if implements import infer in instanceof interface is keyof let module namespace never new null number object of package private protected public readonly require return satisfies set static string super switch symbol target this throw throws true try type typeof unique unknown var void while with yield"
	out := map[string]struct{}{}
	for _, word := range strings.Fields(words) {
		out[word] = struct{}{}
	}
	return out
}()

// sanitizeTsAlias converts a package/path fragment into a valid TS
// identifier: proto package segments are identifiers already, but a
// derived no-package name comes from a file basename such as
// "my-dep" or "123proto", whose dash/digit start would emit
// `import * as my-dep` syntax errors.
func sanitizeTsAlias(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '_' || r == '$' || ('A' <= r && r <= 'Z') || ('a' <= r && r <= 'z') || ('0' <= r && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	alias := b.String()
	if alias == "" || (alias[0] >= '0' && alias[0] <= '9') {
		return "_" + alias
	}
	if _, reserved := tsReservedImportAliases[alias]; reserved {
		return "_" + alias
	}
	return alias
}

// registerPackage registers a namespace import for a proto package and
// returns its alias. Module files are named by full package ("./ops.demo");
// the alias replaces dots with underscores, suffixed on collision.
func (i *Imports) registerPackage(pkg string) string {
	alias := sanitizeTsAlias(pkg)
	if assigned, ok := i.packageAliases[pkg]; ok {
		alias = assigned
	}
	path := "./" + pkg
	for {
		taken := ""
		for _, e := range i.imported {
			if e.name == alias {
				taken = e.path
				break
			}
		}
		// A bare type-import with this name (an enum imported by simple
		// name) or a locally declared top-level name would collide with
		// the namespace alias in the same file.
		clash := false
		for _, entry := range i.typeImports {
			for _, n := range entry.names {
				if n == alias {
					clash = true
				}
			}
		}
		if _, isLocal := i.locals[alias]; isLocal {
			clash = true
		}
		if taken == "" && !clash {
			i.addImported(NewImportPath(alias, path))
			return alias
		}
		if taken == path && !clash {
			return alias
		}
		alias += "_"
	}
}

// addEnumTypeImport records a bare type import for an enum, or falls back
// to a namespace-qualified reference when the bare name is already bound
// to a different module (two packages each exporting an enum Status would
// otherwise emit two `import type { Status }` lines, TS2300).
func (i *Imports) addEnumTypeImport(path, name string, order int) string {
	// A locally declared name (e.g. this file's own Status enum) or an
	// enum name shared by other packages forces the namespace-qualified
	// fallback below: two files of one package merge into one module.
	_, collision := i.locals[name]
	if _, ambiguous := i.ambiguousEnums[name]; ambiguous {
		collision = true
	}
	for _, entry := range i.typeImports {
		if entry.path == path {
			continue
		}
		for _, existing := range entry.names {
			if existing == name {
				collision = true
			}
		}
	}
	if !collision {
		for _, e := range i.imported {
			if e.name == name && e.path != path {
				collision = true
			}
		}
	}
	if !collision {
		i.addTypeImport(path, name, order)
		return name
	}
	alias := sanitizeTsAlias(strings.TrimPrefix(path, "./"))
	if assigned, ok := i.packageAliases[strings.TrimPrefix(path, "./")]; ok {
		alias = assigned
	}
	if alias == "" {
		alias = "ns"
	}
	for {
		taken := ""
		for _, e := range i.imported {
			if e.name == alias {
				taken = e.path
				break
			}
		}
		// The alias must also avoid bare type-import names and locally
		// declared names already bound in this file (e.g. an imported
		// enum literally named pb next to package pb).
		clash := false
		if _, isLocal := i.locals[alias]; isLocal {
			clash = true
		}
		for _, entry := range i.typeImports {
			for _, n := range entry.names {
				if n == alias {
					clash = true
				}
			}
		}
		if (taken == "" || taken == path) && !clash {
			break
		}
		alias += "_"
	}
	i.addImported(NewImportPath(alias, path))
	return alias + "." + name
}

// relativeTypeName strips the package prefix from a type full name.
func relativeTypeName(typeName, pkg string) string {
	if pkg == "" {
		return typeName
	}
	return strings.TrimPrefix(typeName, pkg+".")
}

// findTypeByName resolves a single-segment type name when exactly one known
// type ends with it, returning the reference ImportType should produce.
func (i *Imports) findTypeByName(name string) (string, bool) {
	var found []string
	for full := range i.typePackages {
		if full == name || strings.HasSuffix(full, "."+name) {
			found = append(found, full)
		}
	}
	if len(found) != 1 {
		return "", false
	}
	full := found[0]
	pkg := i.typePackages[full]
	rel := relativeTypeName(full, pkg)
	if pkg == "" || pkg == i.packageName {
		return rel, true
	}
	return i.registerPackage(pkg) + "." + rel, true
}

// NewEmptyImports creates an empty Imports instance.
func NewEmptyImports() *Imports {
	return &Imports{}
}

// ImportPath records a dynamic import path.
func (i *Imports) ImportPath(importPath ImportPath) {
	if importPath.name == i.packageName {
		return
	}
	i.addImported(importPath)
}

// ImportEnumType imports an enum as a type-only binding and returns its local name.
func (i *Imports) ImportEnumType(enumFullName string) string {
	parts := splitTypeName(enumFullName)
	if len(parts) == 0 {
		return enumFullName
	}
	enumName := parts[len(parts)-1]
	if len(parts) == 1 {
		if ref, ok := i.findEnumPackage(enumName); ok {
			if ref != "" {
				return i.addEnumTypeImport("./"+ref, enumName, 0)
			}
			return enumName
		}
		if path, _, ok := i.resolveLookupPath(enumName); ok {
			return i.addEnumTypeImport(path, enumName, 0)
		}
		return enumName
	}
	if pkg, ok := i.typePackages[enumFullName]; ok {
		rel := relativeTypeName(enumFullName, pkg)
		if pkg == "" || pkg == i.packageName {
			return rel
		}
		if strings.Contains(rel, ".") {
			// Nested enum: exported inside its parent message namespace, so
			// import the parent type and reference Parent.Enum.
			idx := strings.Index(rel, ".")
			return i.addEnumTypeImport("./"+pkg, rel[:idx], 0) + rel[idx:]
		}
		return i.addEnumTypeImport("./"+pkg, enumName, 0)
	}
	if i.packageName != "" && strings.HasPrefix(enumFullName, i.packageName+".") {
		return enumName
	}
	if parts[0] == i.packageName {
		return enumName
	}
	if _, jsDts := i.jsDtsEnums[enumFullName]; jsDts {
		return i.addEnumTypeImport("./"+parts[0], enumName, 0)
	}
	if path, order, ok := i.resolveLookupPath(enumName); ok {
		return i.addEnumTypeImport(path, enumName, order)
	}
	return i.addEnumTypeImport(`./`+parts[0], enumName, 0)
}

// findEnumPackage resolves a single-segment enum name to its package when
// exactly one known enum matches. It returns the package, or "" (with
// ok=true) for a same-package match that needs no import.
func (i *Imports) findEnumPackage(name string) (string, bool) {
	var found []string
	for full, pkg := range i.typePackages {
		if full == name || strings.HasSuffix(full, "."+name) {
			found = append(found, pkg)
		}
	}
	if len(found) != 1 {
		return "", false
	}
	pkg := found[0]
	if pkg == "" || pkg == i.packageName {
		return "", true
	}
	return pkg, true
}

// ImportType imports a type and returns its local reference.
func (i *Imports) ImportType(typeName string) string {
	parts := splitTypeName(typeName)
	if len(parts) == 1 {
		if ref, ok := i.findTypeByName(parts[0]); ok {
			return ref
		}
		typeTail := "/" + parts[0]
		for _, s := range i.lookup {
			if strings.HasSuffix(s, typeTail) {
				prefix := ""
				relative := s
				if m := prefixPattern.FindStringSubmatch(s); len(m) > 1 {
					prefix = m[1]
					relative = strings.TrimPrefix(s, prefix)
				}
				path := strings.TrimSuffix(relative, "/"+parts[0])
				name := sanitizeTsAlias(path[strings.LastIndex(path, "/")+1:])
				// A locally declared top-level name or bare type-import with
				// this alias would duplicate the namespace binding.
				for {
					clash := false
					if _, isLocal := i.locals[name]; isLocal {
						clash = true
					}
					for _, entry := range i.typeImports {
						for _, n := range entry.names {
							if n == name {
								clash = true
							}
						}
					}
					if !clash {
						break
					}
					name += "_"
				}
				order := -1
				if prefix != "" && !strings.HasPrefix(prefix, "/") {
					order = 0
				}
				i.addImported(NewImportPathOrdered(name, prefix+path, order))
				return name + "." + typeName
			}
		}
		// Single-segment interface names (IDep for a no-package Dep)
		// are not typePackages keys; retry with the class name and
		// keep the I-prefix on the qualified reference, instead of
		// emitting a bare IDep that nothing imports.
		if stripped := stripInterfacePrefix(typeName); stripped != typeName {
			if ref, ok := i.findTypeByName(stripped); ok {
				idx := strings.LastIndex(ref, ".")
				return ref[:idx+1] + "I" + ref[idx+1:]
			}
		}
		return typeName
	}
	if pkg, ok := i.typePackages[typeName]; ok {
		rel := relativeTypeName(typeName, pkg)
		if pkg == "" || pkg == i.packageName {
			return rel
		}
		return i.registerPackage(pkg) + "." + rel
	}
	// Interface names (IInner for Inner) are not map keys; retry with the
	// class name and keep the I-prefix in the relative reference.
	if stripped := stripInterfacePrefix(typeName); stripped != typeName {
		if pkg, ok := i.typePackages[stripped]; ok {
			rel := relativeTypeName(typeName, pkg)
			if pkg == "" || pkg == i.packageName {
				return rel
			}
			return i.registerPackage(pkg) + "." + rel
		}
	}
	if i.packageName != "" && strings.HasPrefix(typeName, i.packageName+".") {
		return typeName[len(i.packageName)+1:]
	}
	if parts[0] == i.packageName {
		return typeName[strings.Index(typeName, ".")+1:]
	}
	i.addImported(NewImportPath(parts[0], "./"+parts[0]))
	return typeName
}

func (i *Imports) resolveLookupPath(typeName string) (path string, order int, ok bool) {
	typeTail := "/" + typeName
	for _, s := range i.lookup {
		if !strings.HasSuffix(s, typeTail) {
			continue
		}
		prefix := ""
		relative := s
		if m := prefixPattern.FindStringSubmatch(s); len(m) > 1 {
			prefix = m[1]
			relative = strings.TrimPrefix(s, prefix)
		}
		resolved := prefix + strings.TrimSuffix(relative, "/"+typeName)
		resolvedOrder := -1
		if prefix != "" && !strings.HasPrefix(prefix, "/") {
			resolvedOrder = 0
		}
		return resolved, resolvedOrder, true
	}
	return "", 0, false
}

// HasLookup reports whether a single-part type name resolves via lookup paths.
func (i *Imports) HasLookup(typeName string) bool {
	_, _, ok := i.resolveLookupPath(typeName)
	return ok
}

// HasRawIdentifier reports whether a raw import line references name.
func (i *Imports) HasRawIdentifier(name string) bool {
	for _, line := range i.imports {
		if strings.Contains(line, name) {
			return true
		}
	}
	return false
}

func (i *Imports) addImported(importPath ImportPath) {
	for _, path := range i.imported {
		if path.name == importPath.name {
			return
		}
	}
	i.imported = append(i.imported, importPath)
}

func (i *Imports) addTypeImport(path, name string, order int) {
	for idx, entry := range i.typeImports {
		if entry.path != path {
			continue
		}
		for _, existing := range entry.names {
			if existing == name {
				return
			}
		}
		i.typeImports[idx].names = append(i.typeImports[idx].names, name)
		sort.Strings(i.typeImports[idx].names)
		return
	}
	i.typeImports = append(i.typeImports, TypeImport{
		path:  path,
		names: []string{name},
		order: order,
	})
}

// AddRawImport appends a raw import line (e.g. class-validator decorators).
// class-validator named imports are merged into a single line.
func (i *Imports) AddRawImport(line string) {
	if strings.HasPrefix(line, "import {") && strings.Contains(line, "class-validator") {
		names := parseValidatorNames(line)
		for idx, existing := range i.imports {
			if !strings.Contains(existing, "class-validator") {
				continue
			}
			merged := mergeValidatorNames(existing, names)
			i.imports[idx] = merged
			sort.Strings(i.imports)
			return
		}
	}
	for _, existing := range i.imports {
		if existing == line {
			return
		}
	}
	i.imports = append(i.imports, line)
	sort.Strings(i.imports)
}

func parseValidatorNames(line string) []string {
	start := strings.Index(line, "{")
	end := strings.Index(line, "}")
	if start < 0 || end < 0 || end <= start {
		return nil
	}
	var out []string
	for _, part := range strings.Split(line[start+1:end], ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func mergeValidatorNames(existing string, names []string) string {
	seen := map[string]struct{}{}
	var all []string
	for _, n := range append(parseValidatorNames(existing), names...) {
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		all = append(all, n)
	}
	sort.Strings(all)
	return `import { ` + strings.Join(all, ", ") + ` } from "class-validator";`
}

// ToList returns import statements.
func (i *Imports) ToList() []string {
	sortedTypeImports := append([]TypeImport{}, i.typeImports...)
	sort.Slice(sortedTypeImports, func(a, b int) bool {
		if sortedTypeImports[a].order != 0 || sortedTypeImports[b].order != 0 {
			if sortedTypeImports[a].order != sortedTypeImports[b].order {
				return sortedTypeImports[a].order < sortedTypeImports[b].order
			}
		}
		return sortedTypeImports[a].path < sortedTypeImports[b].path
	})

	sorted := append([]ImportPath{}, i.imported...)
	sort.Slice(sorted, func(a, b int) bool {
		if sorted[a].order != 0 || sorted[b].order != 0 {
			if sorted[a].order != sorted[b].order {
				return sorted[a].order < sorted[b].order
			}
		}
		return sorted[a].name < sorted[b].name
	})

	out := make([]string, 0, len(sortedTypeImports)+len(sorted)+len(i.imports))
	for _, entry := range sortedTypeImports {
		out = append(out, `import type { `+strings.Join(entry.names, ", ")+` } from "`+entry.path+`";`)
	}
	for _, e := range sorted {
		out = append(out, `import * as `+e.name+` from "`+e.path+`";`)
	}
	out = append(out, i.imports...)
	return out
}

// stripInterfacePrefix removes the I marker ToInterfaceName adds to the
// last segment (IInner -> Inner).
func stripInterfacePrefix(typeName string) string {
	idx := strings.LastIndex(typeName, ".")
	last := typeName[idx+1:]
	if len(last) > 1 && strings.HasPrefix(last, "I") {
		return typeName[:idx+1] + last[1:]
	}
	return typeName
}

func splitTypeName(typeName string) []string {
	var parts []string
	for _, part := range strings.Split(typeName, ".") {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}
