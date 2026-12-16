package tsgen

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/jinganix/webpb/plugin/internal/core"
	"github.com/jinganix/webpb/plugin/internal/template"
	"google.golang.org/protobuf/reflect/protoreflect"
)

var (
	tsEngineOnce sync.Once
	tsEngine     *template.Engine
	tsEngineErr  error
)

func sharedTSEngine() (*template.Engine, error) {
	tsEngineOnce.Do(func() {
		tsEngine, tsEngineErr = template.NewTSEngine()
	})
	return tsEngine, tsEngineErr
}

// Generator generates TypeScript source files.
type Generator struct{}

// FileOutput holds the main package file and any extra enum split files.
type FileOutput struct {
	MainTS string
	Extra  map[string]string
}

// NewGenerator creates a TypeScript generator.
func NewGenerator() *Generator {
	return &Generator{}
}

// Generate generates TypeScript outputs for a protobuf file.
func (g *Generator) Generate(ctx *GeneratorContext, fd protoreflect.FileDescriptor) (*FileOutput, error) {
	engine, err := sharedTSEngine()
	if err != nil {
		return nil, err
	}
	if shouldIgnore(EffectivePackage(fd)) {
		return &FileOutput{}, nil
	}
	if err := checkTsDerivedNameCollisions(ctx.AllDescriptors, fd); err != nil {
		return nil, err
	}
	imports := NewImportsWithTypePackages(EffectivePackage(fd), getImports(fd), getLookup(fd), ctx.JsDtsEnums, buildTypePackages(ctx.AllDescriptors))
	imports.SetPackageAliases(ctx.PackageAliases)
	imports.SetAmbiguousEnums(ctx.AmbiguousEnumNames[EffectivePackage(fd)])
	locals := tsLocalNames(fd, ctx.AllDescriptors)
	for name := range ctx.ModuleLocals[EffectivePackage(fd)] {
		locals[name] = struct{}{}
	}
	imports.SetLocals(locals)
	var messages []string
	var shimBlocks []string
	extra := map[string]string{}
	enumGen := NewEnumGenerator(fd)
	enumGen.packageNames = ctx.PackageNames
	enums := fd.Enums()
	for i := 0; i < enums.Len(); i++ {
		descriptor := enums.Get(i)
		// Enums of different packages can share a simple name; the
		// context assigns distinct split-file bases so the plugin does
		// not reject the request as a duplicate output file.
		enumName := string(descriptor.Name())
		if base := ctx.JsDtsEnumFiles[string(descriptor.FullName())]; base != "" {
			enumName = base
		}
		enumGen.splitFileName = enumName
		outputs, err := enumGen.GenerateOutputs(descriptor)
		if err != nil {
			return nil, err
		}
		if outputs.InlineTS != "" {
			messages = append(messages, outputs.InlineTS)
		}
		if enumGen.UsesJsDts(descriptor) {
			shim, err := enumGen.GenerateShim(descriptor)
			if err != nil {
				return nil, err
			}
			if shim != "" {
				shimBlocks = append(shimBlocks, shim)
			}
		}
		if outputs.DTS != "" {
			extra[enumName+".d.ts"] = wrapEnumSplitFile(fd.Path(), outputs.DTS)
		}
		if outputs.JS != "" {
			extra[enumName+".js"] = wrapEnumSplitFile(fd.Path(), outputs.JS)
		}
	}
	var dynamicImports []string
	msgGen := NewMessageGenerator(imports, fd, ctx.AllDescriptors)
	msgTypes := fd.Messages()
	var orderedMsgs []protoreflect.MessageDescriptor
	for i := 0; i < msgTypes.Len(); i++ {
		orderedMsgs = append(orderedMsgs, msgTypes.Get(i))
	}
	for _, descriptor := range orderMessagesByExtends(orderedMsgs, ctx.AllDescriptors) {
		content, err := msgGen.Generate(descriptor)
		if err != nil {
			return nil, err
		}
		if content == "" {
			continue
		}
		messages = append(messages, content)
		// Register dynamic imports for this message and any nested base
		// messages carrying sub_type (their FromAlias files are keyed by
		// simple name, matching SubTypesGenerator/FromAliasGenerator).
		var collectBases func(protoreflect.MessageDescriptor)
		collectBases = func(msg protoreflect.MessageDescriptor) {
			opt := core.GetMessageOpts(msg, core.HasMessageOpt).GetOpt()
			if opt.GetSubType() != "" {
				if _, ok := ctx.SubTypes[string(msg.FullName())]; ok {
					name := string(msg.Name())
					found := false
					for _, existing := range dynamicImports {
						if existing == name {
							found = true
							break
						}
					}
					if !found {
						dynamicImports = append(dynamicImports, name)
					}
				}
			}
			for i := 0; i < msg.Messages().Len(); i++ {
				collectBases(msg.Messages().Get(i))
			}
		}
		collectBases(descriptor)
	}
	var dynamicImportLines []string
	for _, name := range dynamicImports {
		dynamicImportLines = append(dynamicImportLines, `import("./`+name+`FromAlias");`)
	}
	importLines := imports.ToList()
	var importBlocks []string
	if len(importLines) > 0 {
		importBlocks = append(importBlocks, strings.Join(importLines, "\n"))
	}
	if len(dynamicImportLines) > 0 {
		importBlocks = append(importBlocks, strings.Join(dynamicImportLines, "\n"))
	}
	body := append(shimBlocks, messages...)
	if len(body) == 0 && len(extra) == 0 {
		return &FileOutput{}, nil
	}
	if len(body) == 0 {
		return &FileOutput{MainTS: "", Extra: extra}, nil
	}
	data := map[string]any{
		"filename":   fd.Path(),
		"imports":    strings.Join(importBlocks, "\n"),
		"hasImports": len(importBlocks) > 0,
		"messages":   body,
	}
	content, err := engine.Process("file", data)
	if err != nil {
		return nil, err
	}
	return &FileOutput{
		MainTS: normalizeTsTemplateOutput(content),
		Extra:  extra,
	}, nil
}

// tsLocalNames lists the top-level names this file itself declares, so
// Imports can qualify cross-package bindings that would collide with
// them (a local Status enum vs `import type { Status }` from ./pa).
func tsLocalNames(fd protoreflect.FileDescriptor, all []protoreflect.FileDescriptor) map[string]struct{} {
	names := map[string]struct{}{}
	enumGen := NewEnumGenerator(fd)
	enums := fd.Enums()
	for i := 0; i < enums.Len(); i++ {
		for _, derived := range tsEnumDerivedNames(enumGen, enums.Get(i)) {
			names[derived] = struct{}{}
		}
	}
	msgs := fd.Messages()
	for i := 0; i < msgs.Len(); i++ {
		msg := msgs.Get(i)
		if core.IsAugmentMessage(msg) {
			continue
		}
		name := string(msg.Name())
		names[name] = struct{}{}
		names["I"+name] = struct{}{}
		if core.ResolveTsValidationObjectEnabled(fd) {
			for _, field := range core.GetMemberFields(all, msg) {
				if core.TsValidationRule(core.GetFieldValidation(field)) != nil {
					names[name+"Validation"] = struct{}{}
					break
				}
			}
		}
	}
	return names
}

// tsEnumDerivedNames lists every top-level name one enum emission declares.
func tsEnumDerivedNames(enumGen *EnumGenerator, enum protoreflect.EnumDescriptor) []string {
	name := string(enum.Name())
	data := enumGen.enumTemplateData(enum)
	aliasPrefix, _ := data["aliasPrefix"].(string)
	names := []string{name, name + "Values"}
	if data["autoAlias"] == true {
		names = append(names, aliasPrefix+name, aliasPrefix+name+"Values")
	}
	if data["byName"] == true {
		names = append(names, name+"ByName", name+"Name")
	}
	if data["byValue"] == true {
		names = append(names, name+"ByValue", name+"ByValueKey")
	}
	if data["helpers"] == true && data["byName"] == true {
		names = append(names, data["helperPrefix"].(string)+"FromName")
	}
	if data["helpers"] == true && data["byValue"] == true {
		names = append(names, data["helperPrefix"].(string)+"ToName")
	}
	return names
}

// checkTsDerivedNameCollisions rejects collisions among the top-level
// names one package file exports: message classes and their I-prefixed
// interfaces, validation consts, and every name derived from an enum
// (EnumX/ConstX alias, XValues, XByName, helpers). All types of one
// proto package merge into a single {Package}.ts, so a name derived in
// one file must not repeat a name declared in another (or the same) file.
func checkTsDerivedNameCollisions(all []protoreflect.FileDescriptor, fd protoreflect.FileDescriptor) error {
	pkg := EffectivePackage(fd)
	seen := map[string]string{}
	register := func(name, owner string) error {
		if existing, ok := seen[name]; ok && existing != owner {
			return fmt.Errorf("duplicate TypeScript name %q for %s and %s in package %s", name, existing, owner, pkg)
		}
		seen[name] = owner
		return nil
	}
	seenFiles := map[string]struct{}{}
	check := func(f protoreflect.FileDescriptor) error {
		if f == nil {
			return nil
		}
		if _, dup := seenFiles[f.Path()]; dup {
			return nil
		}
		seenFiles[f.Path()] = struct{}{}
		if shouldIgnore(EffectivePackage(f)) || EffectivePackage(f) != pkg {
			return nil
		}
		enumGen := NewEnumGenerator(f)
		enums := f.Enums()
		for i := 0; i < enums.Len(); i++ {
			enum := enums.Get(i)
			owner := string(enum.FullName())
			for _, derived := range tsEnumDerivedNames(enumGen, enum) {
				if err := register(derived, owner); err != nil {
					return err
				}
			}
		}
		msgs := f.Messages()
		for i := 0; i < msgs.Len(); i++ {
			msg := msgs.Get(i)
			if core.IsAugmentMessage(msg) {
				continue
			}
			owner := string(msg.FullName())
			name := string(msg.Name())
			if err := register(name, owner); err != nil {
				return err
			}
			if err := register("I"+name, owner); err != nil {
				return err
			}
			if core.ResolveTsValidationObjectEnabled(f) {
				hasRule := false
				for _, field := range core.GetMemberFields(all, msg) {
					if core.TsValidationRule(core.GetFieldValidation(field)) != nil {
						hasRule = true
						break
					}
				}
				if hasRule {
					if err := register(name+"Validation", owner); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	if err := check(fd); err != nil {
		return err
	}
	for _, other := range all {
		if err := check(other); err != nil {
			return err
		}
	}
	return nil
}

// EffectivePackage returns the TypeScript module (package) name for
// a file: its proto package, or — for files without a package
// statement — a name derived from the file basename. Without this,
// package-less files were silently skipped (no output file, and
// dangling references from files that import their types) while the
// Java and Go generators emit them.
func EffectivePackage(fd protoreflect.FileDescriptor) string {
	if fd == nil {
		return ""
	}
	if pkg := string(fd.Package()); pkg != "" {
		return pkg
	}
	base := path.Base(fd.Path())
	base = strings.TrimSuffix(base, path.Ext(base))
	if base == "" || base == "." {
		return "webpbpb"
	}
	return base
}

func shouldIgnore(packageName string) bool {
	// Exact package or a subpackage: a substring match also silences
	// unrelated packages such as google.protobufish, which then
	// generate no output at all.
	return packageName == "google.protobuf" || strings.HasPrefix(packageName, "google.protobuf.")
}

func getImports(fd protoreflect.FileDescriptor) []string {
	seen := map[string]struct{}{}
	var imports []string
	for _, src := range [][]string{
		core.GetWebpbFileOpts(fd, core.HasFileTs).GetTs().GetImport(),
		core.GetFileOpts(fd, core.HasFileTs).GetTs().GetImport(),
	} {
		for _, item := range src {
			if _, ok := seen[item]; ok {
				continue
			}
			seen[item] = struct{}{}
			imports = append(imports, item)
		}
	}
	sort.Strings(imports)
	return imports
}

func getLookup(fd protoreflect.FileDescriptor) []string {
	seen := map[string]struct{}{}
	var lookup []string
	for _, d := range core.ResolveTopLevelTypes(fd) {
		for _, nested := range core.ResolveNestedTypes(d) {
			path := "./" + strings.ReplaceAll(string(nested.FullName()), ".", "/")
			if strings.HasPrefix(path, "./google/protobuf/") {
				continue
			}
			if _, ok := seen[path]; ok {
				continue
			}
			seen[path] = struct{}{}
			lookup = append(lookup, path)
		}
	}
	sort.Strings(lookup)
	return lookup
}
