package gogen

import (
	"fmt"
	"go/format"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/commons"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Options configures Go code generation.
type Options struct {
	// Package is the Go package name used by every generated file.
	Package string
	// Module is the import prefix of the generated package (documentation only).
	Module string
	// RuntimeImport is the import path of the Go runtime referenced by
	// polymorphism (sub_type/sub_values) helpers.
	RuntimeImport string
	// AutoAlias derives wire keys from proto field names for every file.
	AutoAlias bool
	// EnumAutoAlias emits the alias enum type for every enum.
	EnumAutoAlias bool
	// Int64AsString renders int64/uint64 fields as Go strings for every file.
	Int64AsString bool
}

const defaultRuntimeImport = "github.com/jinganix/webpb/runtime/go"

// File is a generated source file.
type File struct {
	Name    string
	Content string
}

// Generator renders protobuf descriptors into Go source.
type Generator struct{}

// NewGenerator creates a Go generator.
func NewGenerator() *Generator {
	return &Generator{}
}

func shouldIgnore(packageName string) bool {
	// Exact package or a subpackage: a substring match also silences
	// unrelated packages such as google.protobufish, which then
	// generate no output at all.
	return packageName == "" || packageName == "google.protobuf" || strings.HasPrefix(packageName, "google.protobuf.")
}

func firstUpper(name string) string {
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// goName converts a snake_case protobuf identifier to an exported Go name.
func goName(name string) string {
	parts := strings.Split(name, "_")
	var b strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		b.WriteString(firstUpper(part))
	}
	if b.Len() == 0 {
		return firstUpper(name)
	}
	return b.String()
}

// exportGoTypeName makes a flattened proto type name usable from other
// packages: Go identifiers starting lowercase cannot be referenced
// cross-package, so a proto type `foo` (or `_foo`) must emit `Foo`.
func exportGoTypeName(name string) string {
	trimmed := strings.TrimLeft(name, "_")
	if trimmed == "" {
		return name
	}
	return firstUpper(trimmed)
}

// goTypeName flattens nested declarations as Parent_Child.
func goTypeName(descriptor protoreflect.Descriptor) string {
	name := string(descriptor.Name())
	if message, ok := descriptor.Parent().(protoreflect.MessageDescriptor); ok {
		return goTypeName(message) + "_" + name
	}
	return exportGoTypeName(name)
}

// goKeywords cannot be used as Go type names. Flattened names of nested
// types contain "_", so only single-segment proto names can collide.
var goKeywords = map[string]struct{}{
	"break": {}, "case": {}, "chan": {}, "const": {}, "continue": {},
	"default": {}, "defer": {}, "else": {}, "fallthrough": {}, "for": {},
	"func": {}, "go": {}, "goto": {}, "if": {}, "import": {},
	"interface": {}, "map": {}, "package": {}, "range": {}, "return": {},
	"select": {}, "struct": {}, "switch": {}, "type": {}, "var": {},
}

// goMethodNames are generated on every message struct; a field whose Go
// name matches one would duplicate the method declaration.
var goMethodNames = map[string]struct{}{
	"WebpbClass": {}, "WebpbMethod": {}, "WebpbContext": {}, "WebpbPath": {},
}

func scalarType(kind protoreflect.Kind) string {
	switch kind {
	case protoreflect.DoubleKind:
		return "float64"
	case protoreflect.FloatKind:
		return "float32"
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return "int64"
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return "uint64"
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return "int32"
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return "uint32"
	case protoreflect.BoolKind:
		return "bool"
	case protoreflect.StringKind:
		return "string"
	case protoreflect.BytesKind:
		return "[]byte"
	default:
		return "any"
	}
}

func elementType(field protoreflect.FieldDescriptor, int64AsString bool, resolver *goTypeResolver) string {
	switch field.Kind() {
	case protoreflect.EnumKind:
		return resolver.qualify(field.Enum())
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return "*" + resolver.qualify(field.Message())
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind,
		protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		if int64AsString {
			return "string"
		}
		return scalarType(field.Kind())
	default:
		return scalarType(field.Kind())
	}
}

// needsPointer gives singular fields with explicit presence (proto2 optional /
// required, proto3 optional, oneof members) a pointer so unset values are
// distinguishable on the wire.
func needsPointer(field protoreflect.FieldDescriptor) bool {
	if field.IsList() || field.IsMap() || !field.HasPresence() {
		return false
	}
	switch field.Kind() {
	case protoreflect.BytesKind, protoreflect.MessageKind, protoreflect.GroupKind:
		return false
	}
	return true
}

func fieldType(field protoreflect.FieldDescriptor, int64AsString bool, resolver *goTypeResolver) string {
	if field.IsMap() {
		key := scalarType(core.GetMapKeyDescriptor(field).Kind())
		value := elementType(core.GetMapValueDescriptor(field), int64AsString, resolver)
		return "map[" + key + "]" + value
	}
	if field.IsList() {
		return "[]" + elementType(field, int64AsString, resolver)
	}
	base := elementType(field, int64AsString, resolver)
	if needsPointer(field) {
		return "*" + base
	}
	return base
}

// goSettings captures the resolved Go language options for one proto file.
type goSettings struct {
	autoAlias     bool
	enumAutoAlias bool
	int64AsString bool
	pkg           string
}

func resolveSettings(fd protoreflect.FileDescriptor, options Options) goSettings {
	settings := goSettings{
		autoAlias:     options.AutoAlias,
		enumAutoAlias: options.EnumAutoAlias,
		int64AsString: options.Int64AsString,
	}
	apply := func(goOpts *webpb.GoFileOpts) {
		if goOpts == nil {
			return
		}
		settings.autoAlias = settings.autoAlias || goOpts.GetAutoAlias()
		settings.enumAutoAlias = settings.enumAutoAlias || goOpts.GetEnumAutoAlias()
		settings.int64AsString = settings.int64AsString || goOpts.GetInt64AsString()
		if settings.pkg == "" && goOpts.GetPackage() != "" {
			settings.pkg = goOpts.GetPackage()
		}
	}
	apply(core.GetWebpbFileOpts(fd, core.HasFileGo).GetGo())
	apply(core.GetFileOpts(fd, core.HasFileGo).GetGo())
	if settings.pkg == "" {
		settings.pkg = goPackageOption(fd)
	}
	// The package= plugin parameter is only a default: a file's own
	// go.package / go_package wins (see README). Treating it as an
	// override flattened well-known types (google.protobuf.Timestamp
	// has go_package .../timestamppb and no generated file) into the
	// caller's package, producing bare *Timestamp references that do
	// not compile.
	if settings.pkg == "" {
		settings.pkg = options.Package
	}
	if settings.pkg == "" {
		settings.pkg = "webpbpb"
	}
	return settings
}

// validateGoPackageName rejects package names that cannot appear in a
// `package <name>` clause. The name comes from free-form options
// (go_package, (f_opts).go.package, or the package= plugin parameter),
// so "type" or "my-pkg" would otherwise surface only as a cryptic
// go/format parse error in generated code.
func validateGoPackageName(pkg string) error {
	valid := pkg != ""
	for i, c := range pkg {
		if !(unicode.IsLetter(c) || c == '_' || i > 0 && unicode.IsDigit(c)) {
			valid = false
			break
		}
	}
	if _, keyword := goKeywords[pkg]; keyword {
		valid = false
	}
	if !valid {
		return fmt.Errorf("invalid Go package name %q: must be a valid Go identifier and not a keyword (check the go_package option or package= plugin parameter)", pkg)
	}
	return nil
}

// goPackageOption reads the standard `go_package` file option.
func goPackageOption(fd protoreflect.FileDescriptor) string {
	options := protodesc.ToFileDescriptorProto(fd).GetOptions()
	value := options.GetGoPackage()
	if value == "" {
		return ""
	}
	if idx := strings.LastIndex(value, ";"); idx >= 0 {
		return value[idx+1:]
	}
	return path.Base(value)
}

// goImportPath reads the import-path half of the standard `go_package`
// option (`example.com/foo/bar;bar` -> `example.com/foo/bar`).
func goImportPath(fd protoreflect.FileDescriptor) string {
	options := protodesc.ToFileDescriptorProto(fd).GetOptions()
	value := options.GetGoPackage()
	if idx := strings.LastIndex(value, ";"); idx >= 0 {
		return value[:idx]
	}
	return value
}

// goTypeResolver qualifies references to types declared in another Go
// package (a file with its own go_package, or a well-known type such as
// google.protobuf.Any) with an import alias. Types in the same resolved
// package stay bare. Without this, a cross-package field emitted a bare
// *Shared / *Any that does not compile in the generated package.
type goTypeResolver struct {
	ownPkg   string
	options  Options
	files    []protoreflect.FileDescriptor
	used     map[string]string   // import alias -> import path
	reserved map[string]struct{} // package-level names emitted by the generator
	err      error
}

func newGoTypeResolver(all []protoreflect.FileDescriptor, options Options, ownPkg string) *goTypeResolver {
	return &goTypeResolver{
		ownPkg:   ownPkg,
		options:  options,
		files:    all,
		used:     map[string]string{},
		reserved: packageDerivedNames(all, options),
	}
}

func (r *goTypeResolver) declaringFile(desc protoreflect.Descriptor) protoreflect.FileDescriptor {
	if pf := desc.ParentFile(); pf != nil {
		return pf
	}
	target := string(desc.FullName())
	for _, f := range r.files {
		if f == nil {
			continue
		}
		for _, m := range collectMessages(f) {
			if string(m.FullName()) == target {
				return f
			}
		}
		for _, e := range collectEnums(f) {
			if string(e.FullName()) == target {
				return f
			}
		}
	}
	return nil
}

func sanitizeGoAlias(name string) string {
	var b strings.Builder
	for _, c := range name {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' {
			b.WriteRune(c)
		} else {
			b.WriteByte('_')
		}
	}
	alias := b.String()
	if alias == "" || alias[0] >= '0' && alias[0] <= '9' {
		alias = "_" + alias
	}
	return alias
}

func (r *goTypeResolver) aliasFor(importPath, pkgName string) string {
	base := sanitizeGoAlias(pkgName)
	alias := base
	for {
		_, keyword := goKeywords[alias]
		_, reserved := r.reserved[alias]
		existing, taken := r.used[alias]
		if !keyword && !reserved && alias != "webpb" && alias != "fmt" && alias != "math" && alias != r.ownPkg &&
			(!taken || existing == importPath) {
			break
		}
		alias += "pb"
	}
	r.used[alias] = importPath
	return alias
}

func (r *goTypeResolver) qualifyWithName(desc protoreflect.Descriptor, typeName string) string {
	pf := r.declaringFile(desc)
	if pf == nil {
		return typeName
	}
	settings := resolveSettings(pf, r.options)
	if settings.pkg == r.ownPkg {
		return typeName
	}
	importPath := goImportPath(pf)
	if importPath == "" {
		if r.err == nil {
			r.err = fmt.Errorf("cannot import Go type %s from %s: file %s declares no go_package import path, add option go_package to that proto or generate all files into one package", typeName, desc.FullName(), pf.Path())
		}
		return typeName
	}
	return r.aliasFor(importPath, settings.pkg) + "." + typeName
}

func (r *goTypeResolver) qualify(desc protoreflect.Descriptor) string {
	// Cross-file references arrive as placeholder descriptors whose
	// Parent() chain is broken, so goTypeName(desc) yields only the
	// simple name (po.Kind) while the defining file emits the flattened
	// name (Outer_Kind). Recompute the flattened name from the full
	// name relative to the declaring file's package.
	if pf := r.declaringFile(desc); pf != nil {
		rel := string(desc.FullName())
		if pkg := string(pf.Package()); pkg != "" {
			rel = strings.TrimPrefix(rel, pkg+".")
		}
		return r.qualifyWithName(desc, exportGoTypeName(strings.ReplaceAll(rel, ".", "_")))
	}
	return r.qualifyWithName(desc, goTypeName(desc))
}

func (r *goTypeResolver) imports() []string {
	aliases := make([]string, 0, len(r.used))
	for alias := range r.used {
		aliases = append(aliases, alias)
	}
	sort.Strings(aliases)
	out := make([]string, 0, len(aliases))
	for _, alias := range aliases {
		out = append(out, fmt.Sprintf("%s %q", alias, r.used[alias]))
	}
	return out
}

func escapeFmt(value string) string {
	return strings.ReplaceAll(value, "%", "%%")
}

// defaultLiteral renders a proto2 explicit default into a Go literal.
// int64AsString fields are Go strings, so their defaults must be quoted
// string literals rather than numbers.
func defaultLiteral(field protoreflect.FieldDescriptor, int64AsString bool, resolver *goTypeResolver) (string, bool) {
	if field.IsList() || field.IsMap() || !field.HasDefault() {
		return "", false
	}
	value := field.Default()
	switch field.Kind() {
	case protoreflect.StringKind:
		return strconv.Quote(value.String()), true
	case protoreflect.BoolKind:
		return strconv.FormatBool(value.Bool()), true
	// Numeric literals must carry an explicit conversion: webpbPtr[T]
	// infers T from the bare literal (int/float64), so *int32/*uint64/
	// *float32 default fields would not compile against the inferred
	// pointer type (and uint64 max overflows int inference entirely).
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return "int32(" + strconv.FormatInt(value.Int(), 10) + ")", true
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		if int64AsString {
			return strconv.Quote(strconv.FormatInt(value.Int(), 10)), true
		}
		return "int64(" + strconv.FormatInt(value.Int(), 10) + ")", true
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return "uint32(" + strconv.FormatUint(value.Uint(), 10) + ")", true
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		if int64AsString {
			return strconv.Quote(strconv.FormatUint(value.Uint(), 10)), true
		}
		return "uint64(" + strconv.FormatUint(value.Uint(), 10) + ")", true
	case protoreflect.BytesKind:
		return "[]byte(" + strconv.Quote(string(value.Bytes())) + ")", true
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		f := value.Float()
		goType := "float64("
		if field.Kind() == protoreflect.FloatKind {
			goType = "float32("
		}
		if math.IsInf(f, 1) {
			return goType + "math.Inf(1))", true
		}
		if math.IsInf(f, -1) {
			return goType + "math.Inf(-1))", true
		}
		if math.IsNaN(f) {
			return goType + "math.NaN())", true
		}
		if f == 0 && math.Signbit(f) {
			// float64(-0) is +0: untyped constants carry no sign.
			return goType + "math.Copysign(0, -1))", true
		}
		return goType + strconv.FormatFloat(f, 'g', -1, 64) + ")", true
	case protoreflect.EnumKind:
		// Cross-file enum types are placeholders with empty value sets;
		// resolve the real enum so the default is not silently dropped.
		enumDesc := field.Enum()
		if resolved := core.ResolveEnum(resolver.files, string(enumDesc.FullName())); resolved != nil {
			enumDesc = resolved
		}
		enumValue := enumDesc.Values().ByNumber(core.EnumDefaultNumber(field, enumDesc))
		if enumValue == nil {
			return "", false
		}
		return resolver.qualify(enumDesc) + "_" + string(enumValue.Name()), true
	default:
		return "", false
	}
}

// toSnakeCase converts a PascalCase file base into snake_case, matching the
// protoc-gen-go naming convention.
func toSnakeCase(name string) string {
	var b strings.Builder
	for i, r := range name {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(r - 'A' + 'a')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// pathArgExpr renders one placeholder argument for fmt.Sprintf in a
// generated WebpbPath method. Single-segment accessors dereference pointer
// fields via webpb.PathValue; dotted accessors go through webpb.PathField
// so a nil intermediate message renders empty instead of panicking on a
// direct m.Test3.Test1 access.
func pathArgExpr(receiver, accessor string) string {
	parts := strings.Split(accessor, ".")
	if len(parts) == 1 {
		return "webpb.PathValue(" + receiver + "." + goName(parts[0]) + ")"
	}
	for i, part := range parts {
		parts[i] = goName(part)
	}
	return "webpb.PathField(" + receiver + ", " + strconv.Quote(strings.Join(parts, ".")) + ")"
}

// queryArgExpr renders one query placeholder argument: the raw field
// value, fetched through PathFieldValue for dotted accessors so a nil
// intermediate yields nil (omitted) instead of panicking.
func queryArgExpr(receiver, accessor string) string {
	parts := strings.Split(accessor, ".")
	if len(parts) == 1 {
		return receiver + "." + goName(parts[0])
	}
	for i, part := range parts {
		parts[i] = goName(part)
	}
	return "webpb.PathFieldValue(" + receiver + ", " + strconv.Quote(strings.Join(parts, ".")) + ")"
}

// pathExpr renders a URL template into a Go format string plus arguments
// for the path portion, and one Go expression per query segment.
// Query placeholders go through webpb.QuerySegment so repeated fields
// expand to one key=value per element and empty values are omitted,
// matching TS query() and the Java runtime; rendering them through
// PathValue comma-joined repeated values into a single parameter the
// Java server then stores as one collection element. Literal query
// segments stay verbatim template text.
func pathExpr(receiver, rawPath string) (string, []string, []string, error) {
	group, err := commons.Of(core.Normalize(rawPath))
	if err != nil {
		return "", nil, nil, err
	}
	var b strings.Builder
	var args []string
	for _, segment := range group.PathSegments() {
		b.WriteString(escapeFmt(segment.Prefix()))
		if segment.IsAccessor() {
			b.WriteString("%v")
			args = append(args, pathArgExpr(receiver, segment.Value()))
		} else {
			b.WriteString(escapeFmt(segment.Value()))
		}
	}
	b.WriteString(escapeFmt(group.Suffix()))
	var queries []string
	for _, query := range group.QuerySegments() {
		if query.IsAccessor() {
			queries = append(queries, "webpb.QuerySegment("+strconv.Quote(query.Key())+", "+queryArgExpr(receiver, query.Value())+")")
			continue
		}
		literal := query.Value()
		if query.Key() != "" {
			literal = query.Key() + "=" + literal
		}
		queries = append(queries, strconv.Quote(literal))
	}
	return b.String(), args, queries, nil
}

func collectEnums(fd protoreflect.FileDescriptor) []protoreflect.EnumDescriptor {
	var out []protoreflect.EnumDescriptor
	var walkMessage func(protoreflect.MessageDescriptor)
	walkMessage = func(message protoreflect.MessageDescriptor) {
		for i := 0; i < message.Enums().Len(); i++ {
			out = append(out, message.Enums().Get(i))
		}
		for i := 0; i < message.Messages().Len(); i++ {
			walkMessage(message.Messages().Get(i))
		}
	}
	for i := 0; i < fd.Enums().Len(); i++ {
		out = append(out, fd.Enums().Get(i))
	}
	for i := 0; i < fd.Messages().Len(); i++ {
		walkMessage(fd.Messages().Get(i))
	}
	return out
}

func collectMessages(fd protoreflect.FileDescriptor) []protoreflect.MessageDescriptor {
	var out []protoreflect.MessageDescriptor
	var walk func(protoreflect.MessageDescriptor)
	walk = func(message protoreflect.MessageDescriptor) {
		out = append(out, message)
		for i := 0; i < message.Messages().Len(); i++ {
			walk(message.Messages().Get(i))
		}
	}
	for i := 0; i < fd.Messages().Len(); i++ {
		walk(fd.Messages().Get(i))
	}
	return out
}

func renderEnum(enum protoreflect.EnumDescriptor, aliasEnabled bool) string {
	primary := renderPrimaryEnum(enum)
	if !aliasEnabled {
		return primary
	}
	name := goTypeName(enum)
	aliasName := "Const" + name
	stringValue := core.IsStringValue(enum)
	var b strings.Builder
	b.WriteString(primary)
	if stringValue {
		fmt.Fprintf(&b, "\ntype %s string\n\n", aliasName)
	} else {
		fmt.Fprintf(&b, "\ntype %s int32\n\n", aliasName)
	}
	b.WriteString("const (\n")
	values := enum.Values()
	for i := 0; i < values.Len(); i++ {
		value := values.Get(i)
		constName := aliasName + "_" + string(value.Name())
		if stringValue {
			literal, explicit := core.EnumValueString(value)
			if !explicit {
				literal = string(value.Name())
			}
			fmt.Fprintf(&b, "\t%s %s = %q\n", constName, aliasName, literal)
		} else {
			fmt.Fprintf(&b, "\t%s %s = %d\n", constName, aliasName, value.Number())
		}
	}
	b.WriteString(")\n")
	fmt.Fprintf(&b, "\nfunc (x %s) Alias() %s { return %s(x) }\n", name, aliasName, aliasName)
	fmt.Fprintf(&b, "\nfunc (x %s) Value() %s { return %s(x) }\n", aliasName, name, name)
	return b.String()
}

func renderPrimaryEnum(enum protoreflect.EnumDescriptor) string {
	name := goTypeName(enum)
	stringValue := core.IsStringValue(enum)
	var b strings.Builder
	if stringValue {
		fmt.Fprintf(&b, "type %s string\n\n", name)
	} else {
		fmt.Fprintf(&b, "type %s int32\n\n", name)
	}
	b.WriteString("const (\n")
	values := enum.Values()
	for i := 0; i < values.Len(); i++ {
		value := values.Get(i)
		constName := name + "_" + string(value.Name())
		if stringValue {
			literal, explicit := core.EnumValueString(value)
			if !explicit {
				literal = string(value.Name())
			}
			fmt.Fprintf(&b, "\t%s %s = %q\n", constName, name, literal)
		} else {
			fmt.Fprintf(&b, "\t%s %s = %d\n", constName, name, value.Number())
		}
	}
	b.WriteString(")\n")
	if stringValue {
		return b.String()
	}
	fmt.Fprintf(&b, "\nvar %sNames = map[%s]string{\n", name, name)
	// Dedupe by number: allow_alias enums declare several names for one
	// number, and duplicate map keys are a Go compile error.
	seenNumbers := map[protoreflect.EnumNumber]struct{}{}
	for i := 0; i < values.Len(); i++ {
		number := values.Get(i).Number()
		if _, ok := seenNumbers[number]; ok {
			continue
		}
		seenNumbers[number] = struct{}{}
		fmt.Fprintf(&b, "\t%s_%s: %q,\n", name, string(values.Get(i).Name()), string(values.Get(i).Name()))
	}
	b.WriteString("}\n")
	fmt.Fprintf(&b, "\nfunc (x %s) String() string {\n", name)
	fmt.Fprintf(&b, "\tif name, ok := %sNames[x]; ok {\n\t\treturn name\n\t}\n\treturn \"\"\n}\n", name)
	return b.String()
}

// validateGoPathFields rejects path accessors that traverse a
// go-omitted field: core.Validation accepts any member field, but the
// generated WebpbPath would reference a struct field that is not emitted.
func validateGoPathFields(all []protoreflect.FileDescriptor, message protoreflect.MessageDescriptor, group commons.SegmentGroup) error {
	for _, segment := range group.Segments() {
		if !segment.IsAccessor() {
			continue
		}
		parts := strings.Split(segment.Value(), ".")
		current := message
		for i, part := range parts {
			var found protoreflect.FieldDescriptor
			for _, f := range core.GetAllFields(all, current) {
				if string(f.Name()) == part {
					found = f
					break
				}
			}
			if found == nil {
				return fmt.Errorf("invalid accessor %s", segment.Value())
			}
			if core.GetFieldOpts(found, core.HasFieldGo).GetGo().GetOmitted() {
				return fmt.Errorf("path accessor %s references go-omitted field %s in %s", segment.Value(), part, current.FullName())
			}
			if i < len(parts)-1 {
				if !core.IsMessage(found) {
					return fmt.Errorf("invalid accessor %s", segment.Value())
				}
				current = found.Message()
				if resolved := core.FindMessageDescriptor(all, current.FullName()); resolved != nil {
					current = resolved
				}
			}
		}
	}
	return nil
}

func renderMessage(
	all []protoreflect.FileDescriptor,
	message protoreflect.MessageDescriptor,
	settings goSettings,
	resolver *goTypeResolver,
) (string, error) {
	options := core.GetMessageOpts(message, core.HasMessageOpt).GetOpt()
	if message.IsMapEntry() {
		return "", nil
	}
	if core.IsAugmentMessage(message) {
		if err := core.CheckAugmentMessage(all, message); err != nil {
			return "", err
		}
		return "", nil
	}
	if err := core.CheckAugmentTarget(all, message); err != nil {
		return "", err
	}
	if err := core.CheckDuplicatedFields(all, message); err != nil {
		return "", err
	}
	if err := core.CheckAliasReserve(all, message); err != nil {
		return "", err
	}
	if err := core.ValidateHTTPMethod(options.GetMethod()); err != nil {
		return "", err
	}
	group, err := commons.Of(core.Normalize(options.GetPath()))
	if err != nil {
		return "", err
	}
	if err := core.Validation(group, message, all); err != nil {
		return "", err
	}
	if err := validateGoPathFields(all, message, group); err != nil {
		return "", err
	}
	if err := core.ValidateContext(options.GetContext()); err != nil {
		return "", err
	}
	msgGo := core.GetMessageOpts(message, core.HasMessageGo).GetGo()
	autoAlias := settings.autoAlias || msgGo.GetAutoAlias()
	name := goTypeName(message)
	aliases := core.GetAutoAliases(all, message)
	fields := core.GetAllFields(all, message)
	// Oneof Case() methods share the struct namespace: a field whose Go
	// name equals a Case method (field choice_case next to oneof choice)
	// would duplicate the method declaration.
	oneofCaseNames := map[string]struct{}{}
	for i := 0; i < message.Oneofs().Len(); i++ {
		oneof := message.Oneofs().Get(i)
		if oneof.IsSynthetic() {
			continue
		}
		caseName := goName(string(oneof.Name())) + "Case"
		if _, dup := oneofCaseNames[caseName]; dup {
			return "", fmt.Errorf("duplicate Go oneof method %q in %s", caseName, message.FullName())
		}
		oneofCaseNames[caseName] = struct{}{}
	}

	var b strings.Builder
	b.WriteString("const (\n")
	fmt.Fprintf(&b, "\t%sClass = %q\n", name, string(message.Name()))
	// Uppercase like the other generators (see tsgen/javagen).
	fmt.Fprintf(&b, "\t%sMethod = %q\n", name, strings.ToUpper(options.GetMethod()))
	fmt.Fprintf(&b, "\t%sContext = %q\n", name, core.Normalize(options.GetContext()))
	b.WriteString(")\n\n")

	fmt.Fprintf(&b, "type %s struct {\n", name)
	rendered := make([]protoreflect.FieldDescriptor, 0, len(fields))
	goValidation := core.ResolveGoValidationMapping(message.ParentFile())
	wireAliases := map[string]string{}
	for _, field := range fields {
		fieldGo := core.GetFieldOpts(field, core.HasFieldGo).GetGo()
		if fieldGo.GetOmitted() {
			continue
		}
		if strings.Trim(string(field.Name()), "_") == "" {
			return "", fmt.Errorf("invalid Go field name %q in %s: all-underscore field names have no exported Go name, rename the proto field", string(field.Name()), message.FullName())
		}
		if valid := core.GetFieldValidation(field); valid != nil {
			if err := core.ValidateFieldValidation(field, valid); err != nil {
				return "", err
			}
		}
		for _, previous := range rendered {
			if goName(string(previous.Name())) == goName(string(field.Name())) {
				return "", fmt.Errorf("duplicate Go field name %q in %s", goName(string(field.Name())), message.FullName())
			}
		}
		if _, ok := goMethodNames[goName(string(field.Name()))]; ok {
			return "", fmt.Errorf("Go field name %q in %s collides with generated method %s, rename the proto field", goName(string(field.Name())), message.FullName(), goName(string(field.Name())))
		}
		if _, ok := oneofCaseNames[goName(string(field.Name()))]; ok {
			return "", fmt.Errorf("Go field name %q in %s collides with generated oneof method %s, rename the proto field", goName(string(field.Name())), message.FullName(), goName(string(field.Name())))
		}
		rendered = append(rendered, field)
		alias := fieldGo.GetAlias()
		if alias == "" && (autoAlias || fieldGo.GetAutoAlias()) {
			alias = aliases[string(field.Name())]
		}
		if alias == "" {
			alias = string(field.Name())
		}
		if existing, ok := wireAliases[alias]; ok {
			return "", fmt.Errorf("duplicate webpb alias %q for fields %q and %q in %s", alias, existing, field.Name(), message.FullName())
		}
		wireAliases[alias] = string(field.Name())
		if core.GetFieldValidation(field) != nil {
			if err := core.ValidateGoValidationMapping(goValidation); err != nil {
				return "", err
			}
		}
		// A comma in the pattern value cannot survive a validator struct
		// tag: commas separate validators, so `regex=^a,b$` reaches the
		// validator as regex=^a plus an unknown `b$` tag. Reject it at
		// codegen (only when the pattern template actually splices the
		// value) instead of emitting a tag that panics at validation time.
		// The same applies to patterns Go's RE2 engine cannot compile
		// (lookahead, backreferences): valid in Java/JavaScript, but the
		// emitted regex= tag makes the validator panic at runtime.
		if valid := core.GetFieldValidation(field); valid != nil &&
			strings.Contains(goValidation.GetPatternTemplate(), "{{value}}") {
			if strings.Contains(valid.GetPattern(), ",") {
				return "", fmt.Errorf("invalid validation pattern for field %s: pattern contains ',' which cannot be represented in a Go validate struct tag (comma separates validators), rewrite the pattern without a comma or use a custom validation function", field.Name())
			}
			// Compile the flag-prefixed value actually spliced into
			// the tag: the raw pattern compiles under RE2 while its
			// (?x) COMMENTS form does not, and the validator would
			// panic on the tag the generator emitted.
			if core.GoRegexpUnsupported(core.GoRegexpValue(valid)) {
				return "", fmt.Errorf("invalid validation pattern for field %s: pattern %q (flags %q) uses a regexp feature Go's RE2 engine cannot compile (lookahead, backreference, or the x flag), rewrite the pattern or use a custom validation function", field.Name(), valid.GetPattern(), valid.GetPatternFlags())
			}
		}
		validateTag := core.RenderGoValidateTag(field, core.GetFieldValidation(field), goValidation)
		tag := fmt.Sprintf("webpb:%q json:%q", alias, alias)
		if validateTag != "" {
			tag += fmt.Sprintf(" validate:%q", validateTag)
		}
		// A backtick in the alias (or validate tag) cannot appear in a
		// raw string literal; fall back to an interpreted literal so
		// generation still succeeds instead of failing go/format.
		tagLiteral := "`" + tag + "`"
		if strings.Contains(tag, "`") {
			tagLiteral = strconv.Quote(tag)
		}
		fmt.Fprintf(
			&b,
			"\t%s %s %s\n",
			goName(string(field.Name())),
			fieldType(field, settings.int64AsString || fieldGo.GetAsString(), resolver),
			tagLiteral,
		)
	}
	b.WriteString("}\n\n")

	hasDefaults := false
	for _, field := range rendered {
		if _, ok := defaultLiteral(field, settings.int64AsString || core.GetFieldOpts(field, core.HasFieldGo).GetGo().GetAsString(), resolver); ok {
			hasDefaults = true
			break
		}
	}
	fmt.Fprintf(&b, "func New%s() *%s {\n", name, name)
	if hasDefaults {
		fmt.Fprintf(&b, "\treturn &%s{\n", name)
		for _, field := range rendered {
			literal, ok := defaultLiteral(field, settings.int64AsString || core.GetFieldOpts(field, core.HasFieldGo).GetGo().GetAsString(), resolver)
			if !ok {
				continue
			}
			if needsPointer(field) {
				literal = "webpbPtr(" + literal + ")"
			}
			fmt.Fprintf(&b, "\t\t%s: %s,\n", goName(string(field.Name())), literal)
		}
		b.WriteString("\t}\n}\n\n")
	} else {
		fmt.Fprintf(&b, "\treturn &%s{}\n}\n\n", name)
	}
	fmt.Fprintf(&b, "func (m *%s) WebpbClass() string { return %sClass }\n", name, name)
	fmt.Fprintf(&b, "func (m *%s) WebpbMethod() string { return %sMethod }\n", name, name)
	fmt.Fprintf(&b, "func (m *%s) WebpbContext() string { return %sContext }\n", name, name)

	format, args, queries, err := pathExpr("m", options.GetPath())
	if err != nil {
		return "", err
	}
	queryExpr := ""
	if len(queries) > 0 {
		queryExpr = " + webpb.JoinQuery(\"?\", " + strings.Join(queries, ", ") + ")"
	}
	if len(args) == 0 {
		// No Sprintf call: undo the %% escaping pathExpr applies for Sprintf.
		fmt.Fprintf(
			&b,
			"func (m *%s) WebpbPath() string { return %q%s }\n",
			name,
			strings.ReplaceAll(format, "%%", "%"),
			queryExpr,
		)
	} else {
		fmt.Fprintf(
			&b,
			"func (m *%s) WebpbPath() string { return fmt.Sprintf(%q, %s)%s }\n",
			name,
			format,
			strings.Join(args, ", "),
			queryExpr,
		)
	}

	oneofs := message.Oneofs()
	for i := 0; i < oneofs.Len(); i++ {
		oneof := oneofs.Get(i)
		if oneof.IsSynthetic() {
			continue
		}
		fmt.Fprintf(&b, "\nfunc (m *%s) %sCase() string {\n", name, goName(string(oneof.Name())))
		for i := 0; i < oneof.Fields().Len(); i++ {
			field := oneof.Fields().Get(i)
			if core.GetFieldOpts(field, core.HasFieldGo).GetGo().GetOmitted() {
				continue
			}
			if core.GetFieldOpts(field, core.HasFieldOpt).GetOpt().GetOmitted() {
				continue
			}
			fmt.Fprintf(
				&b,
				"\tif m.%s != nil {\n\t\treturn %q\n\t}\n",
				goName(string(field.Name())),
				string(field.Name()),
			)
		}
		b.WriteString("\treturn \"\"\n}\n")
	}

	if iface := msgGo.GetImplementsInterface(); iface != "" {
		fmt.Fprintf(
			&b,
			"\ntype %s interface {\n\tWebpbClass() string\n\tWebpbContext() string\n\tWebpbMethod() string\n\tWebpbPath() string\n}\n",
			iface,
		)
		fmt.Fprintf(&b, "\nvar _ %s = (*%s)(nil)\n", iface, name)
	}
	if extends := options.GetExtends(); extends != "" {
		base := core.ResolveMessagePreferFile(all, message, extends)
		if base == nil {
			if strings.Contains(extends, ".") || len(options.GetSubValues()) > 0 {
				return "", fmt.Errorf("extends target not found: %s", extends)
			}
		} else {
			baseIface := core.GetMessageOpts(base, core.HasMessageGo).GetGo().GetImplementsInterface()
			if baseIface != "" {
				fmt.Fprintf(&b, "\nvar _ %s = (*%s)(nil)\n", resolver.qualifyWithName(base, baseIface), name)
			}
		}
	}
	return b.String(), nil
}

// PackageFor resolves the Go package name that Generate would use for a file.
func (g *Generator) PackageFor(fd protoreflect.FileDescriptor, options Options) string {
	return resolveSettings(fd, options).pkg
}

// HelpersFile returns the shared package helper used for optional (pointer)
// proto2 defaults. The CLI emits it once per run.
func (g *Generator) HelpersFile(pkg string) *File {
	if pkg == "" {
		pkg = "webpbpb"
	}
	return &File{
		Name: pkg + "/webpb_helpers.pb.go",
		Content: "// " + core.Header + "\n// " + core.GitURL + "\n\npackage " + pkg + "\n\n" +
			"func webpbPtr[T any](value T) *T { return &value }\n",
	}
}

// subtypeDiscriminatorKeys resolves a sub_value to the registry keys
// the generated FromAliasAny dispatch actually looks up: fmt.Sprint of
// the discriminator value in alias-form data. For an enum discriminator
// a sub_value like "Kind.KIND_A" must register under the enum's numeric
// value ("1") — or its wire string for string_value enums — not the
// literal "Kind.KIND_A", which no alias-form payload ever carries.
// Numeric enums additionally register under the member name, because
// ToAlias yields the named enum value and fmt.Sprint routes through
// its String() method ("KIND_A"), while decoded JSON numbers Sprint
// as "1". TS resolves enum values the same way in its fromAliases
// table. Non-enum discriminators and unresolvable values pass through.
func subtypeDiscriminatorKeys(all []protoreflect.FileDescriptor, base protoreflect.MessageDescriptor, value string) []string {
	if base == nil {
		return []string{value}
	}
	prop := core.GetMessageOpts(base, core.HasMessageOpt).GetOpt().GetSubType()
	if prop == "" {
		return []string{value}
	}
	var discField protoreflect.FieldDescriptor
	for _, field := range core.GetAllFields(all, base) {
		if string(field.Name()) == prop {
			discField = field
			break
		}
	}
	if discField == nil || discField.Kind() != protoreflect.EnumKind {
		return []string{value}
	}
	enumDesc := discField.Enum()
	if enumDesc == nil {
		return []string{value}
	}
	if resolved := core.ResolveEnum(all, string(enumDesc.FullName())); resolved != nil {
		enumDesc = resolved
	}
	vd := core.ResolveEnumValue(all, value)
	if vd == nil {
		return []string{value}
	}
	parentEnum, ok := vd.Parent().(protoreflect.EnumDescriptor)
	if !ok || string(parentEnum.FullName()) != string(enumDesc.FullName()) {
		return []string{value}
	}
	if core.IsStringValue(enumDesc) {
		if wire, explicit := core.EnumValueString(vd); explicit {
			return []string{wire}
		}
		return []string{string(vd.Name())}
	}
	numeric := strconv.FormatInt(int64(vd.Number()), 10)
	if name := string(vd.Name()); name != numeric {
		return []string{numeric, name}
	}
	return []string{numeric}
}

// renderSubTypes emits polymorphism helpers for base messages that declare
// `sub_type` and the sub messages that register via `extends`/`sub_values`.
func renderSubTypes(
	all []protoreflect.FileDescriptor,
	messages []protoreflect.MessageDescriptor,
	settings goSettings,
	resolver *goTypeResolver,
) ([]string, error) {
	type registration struct {
		subGoName string
		baseClass string
		baseDesc  protoreflect.MessageDescriptor
		value     string
	}
	registrations := map[string][]registration{}
	seenRegistrationValues := map[string]string{}
	bases := map[string]protoreflect.MessageDescriptor{}
	for _, message := range messages {
		options := core.GetMessageOpts(message, core.HasMessageOpt).GetOpt()
		if options.GetSubType() != "" {
			bases[goTypeName(message)] = message
			continue
		}
		if options.GetExtends() == "" || len(options.GetSubValues()) == 0 {
			continue
		}
		base := core.ResolveMessagePreferFile(all, message, options.GetExtends())
		if base != nil && strings.HasPrefix(string(base.FullName()), "google.protobuf.") {
			return nil, fmt.Errorf("extends target %s is a well-known type with no webpb subtype registry", base.FullName())
		}
		baseName := options.GetExtends()
		if base != nil {
			baseName = goTypeName(base)
		}
		if _, ok := bases[baseName]; !ok && base == nil {
			for _, candidate := range messages {
				if goTypeName(candidate) == baseName {
					bases[baseName] = candidate
					break
				}
			}
		}
		if _, ok := bases[baseName]; !ok && base == nil {
			return nil, fmt.Errorf("extends target not found: %s", options.GetExtends())
		}
		baseClass := baseName
		if base != nil {
			baseClass = string(base.Name())
		}
		regBase := base
		if regBase == nil {
			regBase = bases[baseName]
		}
		for _, value := range options.GetSubValues() {
			key := baseName + "\x00" + value
			// Two subtypes claiming one discriminator value would leave
			// the later Register silently overwriting the earlier factory
			// in the generated registry; reject like duplicate fields.
			if existing, ok := seenRegistrationValues[key]; ok && existing != goTypeName(message) {
				return nil, fmt.Errorf("duplicate sub_value %q for base %s: claimed by %s and %s", value, baseClass, existing, goTypeName(message))
			}
			seenRegistrationValues[key] = goTypeName(message)
			registrations[baseName] = append(registrations[baseName], registration{
				subGoName: goTypeName(message),
				baseClass: baseClass,
				baseDesc:  regBase,
				value:     value,
			})
		}
	}

	var blocks []string
	for baseName, base := range bases {
		entries := registrations[baseName]
		options := core.GetMessageOpts(base, core.HasMessageOpt).GetOpt()
		prop := options.GetSubType()
		propAlias := prop
		// The discriminator is read from alias-form data, so resolve its
		// wire key exactly like renderMessage does for struct tags:
		// explicit go.alias, then message/field/file auto_alias. Search
		// GetAllFields (not just own fields) so a discriminator declared
		// on an extended parent resolves its field-level alias too.
		for _, field := range core.GetAllFields(all, base) {
			if string(field.Name()) != prop {
				continue
			}
			fieldGo := core.GetFieldOpts(field, core.HasFieldGo).GetGo()
			if fieldGo.GetAlias() != "" {
				propAlias = fieldGo.GetAlias()
			} else if settings.autoAlias || fieldGo.GetAutoAlias() || core.GetMessageOpts(base, core.HasMessageGo).GetGo().GetAutoAlias() {
				if alias, ok := core.GetAutoAliases(all, base)[prop]; ok && alias != "" {
					propAlias = alias
				}
			}
			break
		}
		var b strings.Builder
		fmt.Fprintf(&b, "var %sSubTypes = webpb.NewSubTypeRegistry()\n\n", baseName)
		b.WriteString("func init() {\n")
		seenKeys := map[string]string{}
		for _, entry := range entries {
			keys := subtypeDiscriminatorKeys(all, base, entry.value)
			if existing, ok := seenKeys[keys[0]]; ok && existing != entry.subGoName {
				return nil, fmt.Errorf("duplicate sub_value %q for base %s: claimed by %s and %s", entry.value, string(base.Name()), existing, entry.subGoName)
			}
			for _, key := range keys {
				seenKeys[key] = entry.subGoName
				fmt.Fprintf(
					&b,
					"\t%sSubTypes.Register(%q, %q, func(data map[string]any) (webpb.Message, error) {\n",
					baseName,
					string(base.Name()),
					key,
				)
				fmt.Fprintf(&b, "\t\tmessage := New%s()\n", entry.subGoName)
				b.WriteString("\t\treturn message, webpb.Populate(data, message)\n\t})\n")
			}
		}
		b.WriteString("}\n\n")
		fmt.Fprintf(&b, "func %sFromAliasAny(data map[string]any) (webpb.Message, error) {\n", baseName)
		fmt.Fprintf(
			&b,
			"\tif message, err := %sSubTypes.Create(%q, fmt.Sprint(data[%q]), data); err != nil || message != nil {\n",
			baseName,
			string(base.Name()),
			propAlias,
		)
		b.WriteString("\t\treturn message, err\n\t}\n")
		fmt.Fprintf(&b, "\tmessage := New%s()\n", baseName)
		b.WriteString("\treturn message, webpb.Populate(data, message)\n}\n")
		blocks = append(blocks, b.String())
	}
	// Subtypes whose base is declared in another file register into that
	// file's registry; emitting the var here would duplicate it in the
	// shared package, so only an init() block is emitted.
	for baseName, entries := range registrations {
		if _, own := bases[baseName]; own || len(entries) == 0 {
			continue
		}
		registryRef := baseName + "SubTypes"
		if entries[0].baseDesc != nil {
			registryRef = resolver.qualifyWithName(entries[0].baseDesc, registryRef)
		}
		var b strings.Builder
		b.WriteString("func init() {\n")
		seenKeys := map[string]string{}
		for _, entry := range entries {
			keys := subtypeDiscriminatorKeys(all, entry.baseDesc, entry.value)
			if existing, ok := seenKeys[keys[0]]; ok && existing != entry.subGoName {
				return nil, fmt.Errorf("duplicate sub_value %q for base %s: claimed by %s and %s", entry.value, entry.baseClass, existing, entry.subGoName)
			}
			for _, key := range keys {
				seenKeys[key] = entry.subGoName
				fmt.Fprintf(
					&b,
					"\t%s.Register(%q, %q, func(data map[string]any) (webpb.Message, error) {\n",
					registryRef,
					entry.baseClass,
					key,
				)
				fmt.Fprintf(&b, "\t\tmessage := New%s()\n", entry.subGoName)
				b.WriteString("\t\treturn message, webpb.Populate(data, message)\n\t})\n")
			}
		}
		b.WriteString("}\n")
		blocks = append(blocks, b.String())
	}
	sortStrings(blocks)
	return blocks, nil
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// checkDerivedNames registers every package-level symbol derived from
// the given files (types, enum value consts, New<Name> constructors,
// <Name>Class consts, subtype registries, helpers) and rejects collisions.
func checkDerivedNames(files []protoreflect.FileDescriptor, options Options) error {
	seenTypeNames := map[string]string{"webpbPtr": "shared runtime helper"}
	registerTypeName := func(name, fullName string) error {
		// All-underscore type names (__/_) stay unexported after
		// exportGoTypeName, so cross-package references cannot compile.
		if name != "" && strings.Trim(name, "_") == "" {
			return fmt.Errorf("invalid Go type name %q for %s: consists only of underscores, rename the proto type", name, fullName)
		}
		if _, ok := goKeywords[name]; ok {
			return fmt.Errorf("invalid Go type name %q for %s: Go keyword, rename the proto type", name, fullName)
		}
		if existing, ok := seenTypeNames[name]; ok {
			return fmt.Errorf("duplicate Go type name %q for %s and %s", name, existing, fullName)
		}
		seenTypeNames[name] = fullName
		return nil
	}
	for _, f := range files {
		if err := registerFileDerivedNames(f, options, registerTypeName); err != nil {
			return err
		}
	}
	return nil
}

// registerFileDerivedNames reports every package-level symbol one file emits
// to register. All files of a run share one Go package, so derived names from
// different files can collide: enum Outer.Kind in one file and message
// Outer_Kind in another both flatten to Outer_Kind.
func registerFileDerivedNames(f protoreflect.FileDescriptor, options Options, register func(name, fullName string) error) error {
	if f == nil || shouldIgnore(string(f.Package())) {
		return nil
	}
	fileSettings := resolveSettings(f, options)
	for _, enum := range collectEnums(f) {
		enumName := goTypeName(enum)
		if err := register(enumName, string(enum.FullName())); err != nil {
			return err
		}
		enumGo := core.GetEnumOpts(enum, core.HasEnumGo).GetGo()
		aliasEnabled := fileSettings.enumAutoAlias || enumGo.GetAutoAlias()
		if aliasEnabled {
			if err := register("Const"+enumName, "alias of "+string(enum.FullName())); err != nil {
				return err
			}
		}
		if !core.IsStringValue(enum) {
			if err := register(enumName+"Names", "names map of "+string(enum.FullName())); err != nil {
				return err
			}
		}
		// Enum value consts (Enum_VALUE and ConstEnum_VALUE) share the
		// package namespace too: enum Foo.BAR_BAZ and enum Foo_BAR.BAZ
		// both emit Foo_BAR_BAZ.
		values := enum.Values()
		for i := 0; i < values.Len(); i++ {
			valueName := string(values.Get(i).Name())
			owner := string(enum.FullName()) + "." + valueName
			if err := register(enumName+"_"+valueName, owner); err != nil {
				return err
			}
			if aliasEnabled {
				if err := register("Const"+enumName+"_"+valueName, "alias of "+owner); err != nil {
					return err
				}
			}
		}
	}
	for _, message := range collectMessages(f) {
		if message.IsMapEntry() || core.IsAugmentMessage(message) {
			continue
		}
		name := goTypeName(message)
		fullName := string(message.FullName())
		// Every generated package-level symbol derived from the type name
		// shares one namespace: New<Name>, <Name>Class/<Name>Method/
		// <Name>Context consts, the subtype registry var, and any
		// implements_interface type must not collide with a type name.
		derived := []string{name, "New" + name, name + "Class", name + "Method", name + "Context"}
		if opts := core.GetMessageOpts(message, core.HasMessageOpt).GetOpt(); opts.GetSubType() != "" {
			derived = append(derived, name+"SubTypes", name+"FromAliasAny")
		}
		if iface := core.GetMessageOpts(message, core.HasMessageGo).GetGo().GetImplementsInterface(); iface != "" {
			derived = append(derived, iface)
		}
		for _, derivedName := range derived {
			if err := register(derivedName, fullName); err != nil {
				return err
			}
		}
	}
	return nil
}

// packageDerivedNames collects the package-level symbols the generator
// emits across the request. An import alias in a generated file must not
// reuse one: Go rejects a file-scoped import whose name is also declared
// in the package block (for example an imported package named webpbPtr
// beside the shared webpbPtr helper, or beside a New<Name> function).
func packageDerivedNames(all []protoreflect.FileDescriptor, options Options) map[string]struct{} {
	names := map[string]struct{}{"webpbPtr": {}}
	for _, f := range all {
		_ = registerFileDerivedNames(f, options, func(name, fullName string) error {
			if name != "" {
				names[name] = struct{}{}
			}
			return nil
		})
	}
	return names
}

// CheckPackageCollisions rejects derived-name collisions among the
// target files of one run, grouped by resolved Go package. Files
// sharing a package emit into one namespace, so a flattened or derived
// name (Outer_Kind, NewFoo, ConstFoo_BAR) must be unique across them.
func (g *Generator) CheckPackageCollisions(files []protoreflect.FileDescriptor, options Options) error {
	groups := map[string][]protoreflect.FileDescriptor{}
	var order []string
	for _, f := range files {
		if f == nil || shouldIgnore(string(f.Package())) {
			continue
		}
		pkg := resolveSettings(f, options).pkg
		if err := validateGoPackageName(pkg); err != nil {
			return err
		}
		if _, ok := groups[pkg]; !ok {
			order = append(order, pkg)
		}
		groups[pkg] = append(groups[pkg], f)
	}
	for _, pkg := range order {
		if err := checkDerivedNames(groups[pkg], options); err != nil {
			return err
		}
		// Two subtype messages in different files of one package claiming
		// the same discriminator value for one base would silently
		// overwrite each other's registry factory at init time.
		seenSubValues := map[string]string{}
		for _, f := range groups[pkg] {
			for _, message := range collectMessages(f) {
				opts := core.GetMessageOpts(message, core.HasMessageOpt).GetOpt()
				if opts.GetExtends() == "" {
					continue
				}
				baseKey := opts.GetExtends()
				if base := core.ResolveMessagePreferFile(files, message, opts.GetExtends()); base != nil {
					baseKey = string(base.FullName())
				}
				for _, value := range opts.GetSubValues() {
					key := baseKey + "\x00" + value
					if existing, ok := seenSubValues[key]; ok && existing != string(message.FullName()) {
						return fmt.Errorf("duplicate sub_value %q for base %s: claimed by %s and %s", value, baseKey, existing, message.FullName())
					}
					seenSubValues[key] = string(message.FullName())
				}
			}
		}
	}
	return nil
}

// Generate renders every enum and message of one proto file into a Go source
// file. Files resolving to the same Go package share bare type names;
// references into other packages (including well-known types) are
// qualified with an import derived from that file's go_package.
func (g *Generator) Generate(
	all []protoreflect.FileDescriptor,
	fd protoreflect.FileDescriptor,
	options Options,
) (*File, error) {
	if shouldIgnore(string(fd.Package())) {
		return &File{}, nil
	}
	settings := resolveSettings(fd, options)
	if err := validateGoPackageName(settings.pkg); err != nil {
		return nil, err
	}
	pkg := settings.pkg
	runtimeImport := options.RuntimeImport
	if runtimeImport == "" {
		runtimeImport = defaultRuntimeImport
	}

	// Flattened Go type names must be unique within the file: a nested
	// enum Outer.Kind and a top-level message Outer_Kind both flatten
	// to Outer_Kind, which would emit duplicate declarations.
	if err := checkDerivedNames([]protoreflect.FileDescriptor{fd}, options); err != nil {
		return nil, err
	}

	resolver := newGoTypeResolver(all, options, pkg)
	usesFmt := false   // fmt.Sprintf in WebpbPath, or the webpb runtime import below
	usesWebpb := false // webpb.QuerySegment/JoinQuery in WebpbPath query rendering
	var blocks []string
	for _, enum := range collectEnums(fd) {
		enumGo := core.GetEnumOpts(enum, core.HasEnumGo).GetGo()
		aliasEnabled := settings.enumAutoAlias || enumGo.GetAutoAlias()
		blocks = append(blocks, renderEnum(enum, aliasEnabled))
	}
	messages := collectMessages(fd)
	for _, message := range messages {
		if _, args, queries, err := pathExpr("m", core.GetMessageOpts(message, core.HasMessageOpt).GetOpt().GetPath()); err != nil {
			return nil, err
		} else {
			if len(args) > 0 {
				usesFmt = true
			}
			if len(queries) > 0 {
				usesWebpb = true
			}
		}
		rendered, err := renderMessage(all, message, settings, resolver)
		if err != nil {
			return nil, err
		}
		if rendered != "" {
			blocks = append(blocks, rendered)
		}
	}
	subTypeBlocks, err := renderSubTypes(all, messages, settings, resolver)
	if err != nil {
		return nil, err
	}
	if len(subTypeBlocks) > 0 {
		blocks = append(blocks, subTypeBlocks...)
	}
	if resolver.err != nil {
		return nil, resolver.err
	}
	if len(blocks) == 0 {
		return &File{}, nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "// %s\n", core.Header)
	fmt.Fprintf(&b, "// %s\n", core.GitURL)
	fmt.Fprintf(&b, "// %s\n\n", fd.Path())
	fmt.Fprintf(&b, "package %s\n\n", pkg)
	var imports []string
	if usesFmt {
		imports = append(imports, "\"fmt\"")
	}
	joined := strings.Join(blocks, "\n")
	// BaseFromAliasAny dispatch uses fmt.Sprint; files whose only fmt use
	// is subtype dispatch (no path placeholders) still need the import.
	if strings.Contains(joined, "fmt.Sprint(") && !usesFmt {
		imports = append(imports, "\"fmt\"")
		usesFmt = true
	}
	if strings.Contains(joined, "math.Inf(") || strings.Contains(joined, "math.NaN()") || strings.Contains(joined, "math.Copysign(") {
		imports = append(imports, "\"math\"")
	}
	if len(subTypeBlocks) > 0 || usesFmt || usesWebpb {
		imports = append(imports, "webpb "+strconv.Quote(runtimeImport))
	}
	imports = append(imports, resolver.imports()...)
	if len(imports) > 0 {
		b.WriteString("import (\n")
		for _, line := range imports {
			fmt.Fprintf(&b, "\t%s\n", line)
		}
		b.WriteString(")\n\n")
	}
	b.WriteString(strings.Join(blocks, "\n"))

	base := toSnakeCase(strings.TrimSuffix(path.Base(fd.Path()), path.Ext(fd.Path())))
	content := strings.TrimRight(b.String(), "\n") + "\n"
	formatted, err := format.Source([]byte(content))
	if err != nil {
		return nil, fmt.Errorf("format %s: %w", fd.Path(), err)
	}
	return &File{
		Name:    pkg + "/" + base + ".pb.go",
		Content: string(formatted),
	}, nil
}
