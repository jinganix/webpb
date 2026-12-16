package tsgen

import (
	"sort"
	"strconv"
	"strings"

	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// resolveSubtypeBase resolves an extends target preferring the
// subtype's own file (proto scoping: an unqualified name means the
// same-package type), falling back to the whole request. Resolving
// across all files first picks an unrelated same-named base from
// another package when both exist.
func resolveSubtypeBase(all []protoreflect.FileDescriptor, from protoreflect.MessageDescriptor, extends string) protoreflect.MessageDescriptor {
	return core.ResolveMessagePreferFile(all, from, extends)
}

// GeneratorContext tracks subtype relationships across files.
type GeneratorContext struct {
	AllDescriptors []protoreflect.FileDescriptor
	BaseTypes      map[string]protoreflect.MessageDescriptor
	SubTypes       map[string][]protoreflect.MessageDescriptor
	JsDtsEnums     map[string]struct{}
	// PackageNames holds lowercased EffectivePackage names for every
	// descriptor in the request, for js_dts enum/package file
	// clash detection (see EnumGenerator.packageNameClash).
	PackageNames map[string]struct{}
	// JsDtsEnumFiles maps a js_dts enum's full name to the base name of
	// its split .d.ts/.js files. Enums of different packages may share
	// a simple name; the default {Enum}.d.ts would make the plugin
	// reject the whole request as a duplicate output file.
	JsDtsEnumFiles map[string]string
	// PackageAliases maps each proto package to a namespace import alias
	// unique across the whole request. Several files of one package merge
	// into one TypeScript module, so per-file alias deduction (a.b and
	// a_b both become a_b) would emit two bindings for the same name.
	PackageAliases map[string]string
	// AmbiguousEnumNames maps a TS module to the enum names that files of
	// that module import from more than one package. A bare
	// `import type { Status }` in two files that merge into one module
	// would duplicate the binding; such enums are namespace-qualified.
	AmbiguousEnumNames map[string]map[string]struct{}
	// ModuleLocals holds every top-level name declared by files of each
	// TS module. An import binding in one file must not shadow a type
	// declared in another file that merges into the same module.
	ModuleLocals map[string]map[string]struct{}
}

// NewGeneratorContext builds generator context from request descriptors.
func NewGeneratorContext(all, targets []protoreflect.FileDescriptor) *GeneratorContext {
	ctx := &GeneratorContext{
		AllDescriptors: all,
		BaseTypes:      map[string]protoreflect.MessageDescriptor{},
		SubTypes:       map[string][]protoreflect.MessageDescriptor{},
		PackageNames:   collectPackageNames(all),
	}
	ctx.JsDtsEnums, ctx.JsDtsEnumFiles = collectJsDtsEnums(targets, ctx.PackageNames)
	ctx.PackageAliases = buildPackageAliases(all)
	ctx.AmbiguousEnumNames = collectAmbiguousEnumNames(all, targets)
	ctx.ModuleLocals = map[string]map[string]struct{}{}
	for _, fd := range targets {
		if fd == nil || shouldIgnore(EffectivePackage(fd)) {
			continue
		}
		module := EffectivePackage(fd)
		if ctx.ModuleLocals[module] == nil {
			ctx.ModuleLocals[module] = map[string]struct{}{}
		}
		for name := range tsLocalNames(fd, all) {
			ctx.ModuleLocals[module][name] = struct{}{}
		}
	}
	for _, fileDescriptor := range targets {
		var walk func(protoreflect.MessageDescriptor)
		walk = func(descriptor protoreflect.MessageDescriptor) {
			opt := core.GetMessageOpts(descriptor, core.HasMessageOpt).GetOpt()
			if opt.GetSubType() != "" {
				ctx.BaseTypes[string(descriptor.FullName())] = descriptor
			}
			if opt.GetExtends() != "" && len(opt.GetSubValues()) > 0 {
				key := opt.GetExtends()
				if resolved := resolveSubtypeBase(all, descriptor, opt.GetExtends()); resolved != nil {
					key = string(resolved.FullName())
				}
				ctx.SubTypes[key] = append(ctx.SubTypes[key], descriptor)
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
	return ctx
}

// buildPackageAliases assigns every package a namespace import alias
// that stays unique when multiple files are merged into one module.
// Colliding sanitized aliases get a numeric suffix in package order.
func buildPackageAliases(all []protoreflect.FileDescriptor) map[string]string {
	groups := map[string][]string{}
	for _, fd := range all {
		if fd == nil {
			continue
		}
		pkg := EffectivePackage(fd)
		if shouldIgnore(pkg) {
			continue
		}
		alias := sanitizeTsAlias(pkg)
		found := false
		for _, existing := range groups[alias] {
			if existing == pkg {
				found = true
				break
			}
		}
		if !found {
			groups[alias] = append(groups[alias], pkg)
		}
	}
	aliases := make(map[string]string, len(groups))
	used := map[string]struct{}{}
	bases := make([]string, 0, len(groups))
	for base := range groups {
		bases = append(bases, base)
	}
	sort.Strings(bases)
	for _, base := range bases {
		pkgs := groups[base]
		sort.Strings(pkgs)
		for index, pkg := range pkgs {
			alias := base
			if index > 0 || len(pkgs) > 1 {
				alias = base + "_" + strconv.Itoa(index+1)
			}
			for {
				if _, taken := used[alias]; !taken {
					break
				}
				alias += "_"
			}
			used[alias] = struct{}{}
			aliases[pkg] = alias
		}
	}
	return aliases
}

// collectAmbiguousEnumNames finds enum names imported from two different
// packages by files of the same TS module. Those files merge into one
// module, so a bare type-import binding would be declared twice.
func collectAmbiguousEnumNames(all, targets []protoreflect.FileDescriptor) map[string]map[string]struct{} {
	// module -> enum name -> source packages seen by that module.
	used := map[string]map[string]map[string]struct{}{}
	for _, fd := range targets {
		if fd == nil {
			continue
		}
		module := EffectivePackage(fd)
		if shouldIgnore(module) {
			continue
		}
		var walk func(protoreflect.MessageDescriptor)
		walk = func(msg protoreflect.MessageDescriptor) {
			for _, field := range core.GetAllFields(all, msg) {
				if !core.IsEnum(field) {
					continue
				}
				full := string(field.Enum().FullName())
				if resolved := core.ResolveEnum(all, full); resolved != nil {
					full = string(resolved.FullName())
				}
				source := EffectivePackage(core.ResolveDeclaringFile(all, field.Enum()))
				if source == "" || source == module {
					continue
				}
				name := full[strings.LastIndex(full, ".")+1:]
				if used[module] == nil {
					used[module] = map[string]map[string]struct{}{}
				}
				if used[module][name] == nil {
					used[module][name] = map[string]struct{}{}
				}
				used[module][name][source] = struct{}{}
			}
			for i := 0; i < msg.Messages().Len(); i++ {
				walk(msg.Messages().Get(i))
			}
		}
		for i := 0; i < fd.Messages().Len(); i++ {
			walk(fd.Messages().Get(i))
		}
	}
	ambiguous := map[string]map[string]struct{}{}
	for module, names := range used {
		for name, packages := range names {
			if len(packages) < 2 {
				continue
			}
			if ambiguous[module] == nil {
				ambiguous[module] = map[string]struct{}{}
			}
			ambiguous[module][name] = struct{}{}
		}
	}
	return ambiguous
}

func collectPackageNames(all []protoreflect.FileDescriptor) map[string]struct{} {
	out := map[string]struct{}{}
	for _, fd := range all {
		if fd == nil || shouldIgnore(EffectivePackage(fd)) {
			continue
		}
		out[strings.ToLower(EffectivePackage(fd))] = struct{}{}
	}
	return out
}

func collectJsDtsEnums(targets []protoreflect.FileDescriptor, packageNames map[string]struct{}) (map[string]struct{}, map[string]string) {
	out := map[string]struct{}{}
	files := map[string]string{}
	type candidate struct {
		full, pkg, simple string
	}
	var candidates []candidate
	for _, fd := range targets {
		enums := fd.Enums()
		for i := 0; i < enums.Len(); i++ {
			descriptor := enums.Get(i)
			gen := NewEnumGenerator(fd)
			gen.packageNames = packageNames
			if gen.UsesJsDts(descriptor) {
				full := string(descriptor.FullName())
				out[full] = struct{}{}
				candidates = append(candidates, candidate{full: full, pkg: EffectivePackage(fd), simple: string(descriptor.Name())})
			}
		}
	}
	// Only disambiguate names that actually repeat; a single {Enum}.d.ts
	// keeps the historical output name. Naming is case-insensitive
	// because macOS/Windows filesystems are.
	counts := map[string]int{}
	for _, c := range candidates {
		counts[strings.ToLower(c.simple)]++
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].full < candidates[j].full })
	used := map[string]struct{}{}
	for _, c := range candidates {
		base := c.simple
		if counts[strings.ToLower(c.simple)] > 1 {
			base = sanitizeTsAlias(c.pkg) + "." + c.simple
		}
		unique := base
		for suffix := 2; ; suffix++ {
			if _, taken := used[strings.ToLower(unique)]; !taken {
				break
			}
			unique = base + "_" + strconv.Itoa(suffix)
		}
		used[strings.ToLower(unique)] = struct{}{}
		files[c.full] = unique
	}
	return out, files
}
