package tsgen

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/commons"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const unknownType = "unknown"

// escapeTsStringContent escapes a string for a double-quoted TS string
// literal (without surrounding quotes).
func escapeTsStringContent(value string) string {
	var b strings.Builder
	for len(value) > 0 {
		r, size := utf8.DecodeRuneInString(value)
		// protoc accepts invalid-UTF-8 proto2 string defaults ("\xff");
		// ranging would collapse each bad byte to U+FFFD and corrupt the
		// value. Emit the byte as its Latin-1 code point instead, which
		// keeps distinct bytes distinct.
		if r == utf8.RuneError && size == 1 {
			fmt.Fprintf(&b, `\u%04x`, value[0])
			value = value[1:]
			continue
		}
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r == 0x2028 || r == 0x2029 {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
		value = value[size:]
	}
	return b.String()
}

// escapeTsTemplateContent escapes literal text embedded in a TS template
// literal: backslash, backtick and ${ must not be read as escapes or
// interpolations in the generated path template.
func escapeTsTemplateContent(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, "`", "\\`")
	value = strings.ReplaceAll(value, "${", `\${`)
	// Invalid UTF-8 bytes (protoc accepts them in proto2 option strings)
	// would make the generated .ts file itself invalid UTF-8; emit each
	// bad byte as a \u00XX escape, which template literals also process.
	// The passes above only touch ASCII, so they cannot disturb this.
	var b strings.Builder
	for len(value) > 0 {
		r, size := utf8.DecodeRuneInString(value)
		if r == utf8.RuneError && size == 1 {
			fmt.Fprintf(&b, `\u%04x`, value[0])
			value = value[1:]
			continue
		}
		b.WriteString(value[:size])
		value = value[size:]
	}
	return b.String()
}

var tsPrimitiveTypes = map[protoreflect.Kind]string{
	protoreflect.BoolKind:     "boolean",
	protoreflect.BytesKind:    "Uint8Array",
	protoreflect.DoubleKind:   "number",
	protoreflect.Fixed32Kind:  "number",
	protoreflect.Fixed64Kind:  "number",
	protoreflect.FloatKind:    "number",
	protoreflect.Int32Kind:    "number",
	protoreflect.Int64Kind:    "number",
	protoreflect.Sfixed32Kind: "number",
	protoreflect.Sfixed64Kind: "number",
	protoreflect.Sint32Kind:   "number",
	protoreflect.Sint64Kind:   "number",
	protoreflect.StringKind:   "string",
	protoreflect.Uint32Kind:   "number",
	protoreflect.Uint64Kind:   "number",
}

// MessageGenerator generates TypeScript message classes.
type MessageGenerator struct {
	imports   *Imports
	webpbOpts *webpb.TsFileOpts
	fileOpts  *webpb.TsFileOpts
	allFiles  []protoreflect.FileDescriptor
	// decFileNames caches every type name declared in the descriptor's
	// file (any depth) for decorator-clash checks, computed once.
	decFileNames map[string]struct{}
}

// NewMessageGenerator creates a message generator.
func NewMessageGenerator(imports *Imports, fd protoreflect.FileDescriptor, allFiles []protoreflect.FileDescriptor) *MessageGenerator {
	return &MessageGenerator{
		imports:   imports,
		webpbOpts: core.GetWebpbFileOpts(fd, core.HasFileTs).GetTs(),
		fileOpts:  core.GetFileOpts(fd, core.HasFileTs).GetTs(),
		allFiles:  allFiles,
	}
}

// Generate generates TypeScript source for a message.
func (g *MessageGenerator) Generate(descriptor protoreflect.MessageDescriptor) (string, error) {
	if core.IsAugmentMessage(descriptor) {
		if err := core.CheckAugmentMessage(g.allFiles, descriptor); err != nil {
			return "", err
		}
		return "", nil
	}
	if err := core.CheckAugmentTarget(g.allFiles, descriptor); err != nil {
		return "", err
	}
	if err := core.CheckDuplicatedFields(g.allFiles, descriptor); err != nil {
		return "", err
	}
	if err := core.CheckAliasReserve(g.allFiles, descriptor); err != nil {
		return "", err
	}
	engine, err := sharedTSEngine()
	if err != nil {
		return "", err
	}
	return g.generate(func() (map[string]any, error) {
		return g.getMessageData(descriptor, 0)
	}, "message", 0, engine)
}

func (g *MessageGenerator) generate(supplier func() (map[string]any, error), tmpl string, level int, engine interface {
	Process(string, map[string]any) (string, error)
}) (string, error) {
	data, err := supplier()
	if err != nil {
		return "", err
	}
	g.imports.ImportPath(NewImportPathOrdered("Webpb", "webpb", -1<<31))
	content, err := engine.Process(tmpl, data)
	if err != nil {
		return "", err
	}
	re := regexp.MustCompile(`(?m)^(.+)$`)
	indent := strings.Repeat(" ", level*2)
	return re.ReplaceAllString(content, indent+"$1"), nil
}

// validationConstBlock renders the framework-neutral `<Class>Validation`
// descriptor object, or "" when no field declares constraints.
func validationConstBlock(className string, fields []map[string]any) string {
	var lines []string
	for _, field := range fields {
		rule, _ := field["validation"].(string)
		if rule == "" {
			continue
		}
		name, _ := field["name"].(string)
		lines = append(lines, "  "+name+": "+rule+",")
	}
	if len(lines) == 0 {
		return ""
	}
	return "export const " + className + "Validation = {\n" + strings.Join(lines, "\n") + "\n} as const;"
}

func (g *MessageGenerator) getMessageData(descriptor protoreflect.MessageDescriptor, level int) (map[string]any, error) {
	if err := validateTsTypeName(string(descriptor.Name())); err != nil {
		return nil, err
	}
	opts := core.GetMessageOpts(descriptor, core.HasMessageOpt).GetOpt()
	if err := core.ValidateHTTPMethod(opts.GetMethod()); err != nil {
		return nil, err
	}
	if err := core.ValidateContext(opts.GetContext()); err != nil {
		return nil, err
	}
	extend, extendI, err := g.getExtend(descriptor)
	if err != nil {
		return nil, err
	}
	fields, err := g.getFields(descriptor)
	if err != nil {
		return nil, err
	}
	path, err := g.getPath(descriptor, core.Normalize(opts.GetPath()))
	if err != nil {
		return nil, err
	}
	nested, err := g.getNestedMessages(descriptor, level+1)
	if err != nil {
		return nil, err
	}
	subValues, err := g.getSubValues(descriptor)
	if err != nil {
		return nil, err
	}
	aliases, err := g.getAliases(descriptor)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"extendI":   extendI,
		"extend":    extend,
		"className": string(descriptor.Name()),
		// HTTP methods are emitted uppercase in every language: the
		// Java annotation processor splices the method into
		// RequestMethod.<METHOD>, which only exists uppercase.
		"method":          escapeTsStringContent(strings.ToUpper(opts.GetMethod())),
		"context":         escapeTsStringContent(core.Normalize(opts.GetContext())),
		"path":            path,
		"fields":          fields,
		"validationConst": validationConstBlock(string(descriptor.Name()), fields),
		"nestedMsgs":      nested,
		"omitted":         g.getOmitted(descriptor),
		"aliases":         aliases,
		"aliasMsgs":       g.getAliasMsgs(descriptor),
		"aliasBytes":      g.getAliasBytes(descriptor),
		"sub_type":        g.getSubType(descriptor),
		"sub_type_prop":   g.getSubTypeProp(descriptor),
		"sub_values":      subValues,
	}, nil
}

func (g *MessageGenerator) getOmitted(descriptor protoreflect.MessageDescriptor) []string {
	var omitted []string
	seen := map[string]struct{}{}
	add := func(name string) {
		if _, ok := seen[name]; ok {
			return
		}
		seen[name] = struct{}{}
		omitted = append(omitted, name)
	}
	// Only (opts).opt.omitted fields are excluded from the constructor
	// assign. in_query fields used to be excluded too, when webpbMeta
	// captured the constructor argument p; the closure now reads the
	// live instance (this.field), so excluding an in_query field made
	// create({tag}) silently drop the value and the rendered request
	// lost its query parameter.
	// The extends chain contributes too: a subclass constructor assign
	// copies every input key onto the instance, so a parent's omitted
	// field would be resurrected on subclass instances even though the
	// parent's own constructor drops it. Augment fragments targeting
	// this message contribute their omitted fields the same way.
	chain := append(core.GetExtendedMessagesIn(g.allFiles, descriptor), descriptor)
	for _, member := range chain {
		for i := 0; i < member.Fields().Len(); i++ {
			field := member.Fields().Get(i)
			if core.GetFieldOpts(field, core.HasFieldOpt).GetOpt().GetOmitted() {
				add(string(field.Name()))
			}
		}
	}
	for _, augment := range core.FindAugmentMessages(g.allFiles, descriptor) {
		for i := 0; i < augment.Fields().Len(); i++ {
			field := augment.Fields().Get(i)
			if core.GetFieldOpts(field, core.HasFieldOpt).GetOpt().GetOmitted() {
				add(string(field.Name()))
			}
		}
	}
	// A kept field anywhere in the hierarchy reusing an omitted name
	// (a child defining its own field with the parent's omitted name)
	// must stay assignable: exclusions are name-based, so drop names
	// that are live members of this message.
	kept := map[string]struct{}{}
	for _, field := range core.GetAllFields(g.allFiles, descriptor) {
		kept[string(field.Name())] = struct{}{}
	}
	live := omitted[:0]
	for _, name := range omitted {
		if _, ok := kept[name]; !ok {
			live = append(live, name)
		}
	}
	return live
}

func (g *MessageGenerator) int64AsString(field protoreflect.FieldDescriptor) bool {
	return g.webpbOpts.GetInt64AsString() ||
		g.fileOpts.GetInt64AsString() ||
		core.GetFieldOpts(field, core.HasFieldTs).GetTs().GetAsString()
}

func (g *MessageGenerator) isAutoAlias(descriptor protoreflect.MessageDescriptor, field protoreflect.FieldDescriptor) bool {
	return g.webpbOpts.GetAutoAlias() ||
		g.fileOpts.GetAutoAlias() ||
		core.GetMessageOpts(descriptor, core.HasMessageTs).GetTs().GetAutoAlias() ||
		core.GetFieldOpts(field, core.HasFieldTs).GetTs().GetAutoAlias()
}

func (g *MessageGenerator) getAliases(descriptor protoreflect.MessageDescriptor) (map[string]string, error) {
	autoAliases := core.GetAutoAliases(g.allFiles, descriptor)
	fields := core.GetAllFields(g.allFiles, descriptor)
	aliases := map[string]string{}
	wireKeys := map[string]string{}
	for _, field := range fields {
		alias := core.GetFieldOpts(field, core.HasFieldTs).GetTs().GetAlias()
		wireKey := alias
		if wireKey != "" {
			// webpbMeta is dropped as a source key by the TS runtime's
			// toAlias/unwrapMessage (it carries the generated meta method),
			// so an alias spelled webpbMeta would never round-trip inbound.
			if wireKey == "__proto__" || wireKey == "constructor" || wireKey == "prototype" || wireKey == "webpbMeta" {
				return nil, fmt.Errorf("invalid TypeScript alias %q for field %q in %s: dropped by the TS runtime as an unsafe/reserved key, rename the alias", wireKey, field.Name(), descriptor.FullName())
			}
			// Templates splice aliases into double-quoted string literals;
			// store the escaped content so quotes/backslashes survive.
			aliases[string(field.Name())] = escapeTsStringContent(alias)
		} else if g.isAutoAlias(descriptor, field) {
			wireKey = autoAliases[string(field.Name())]
			aliases[string(field.Name())] = escapeTsStringContent(wireKey)
		} else {
			wireKey = string(field.Name())
		}
		if existing, ok := wireKeys[wireKey]; ok {
			return nil, fmt.Errorf("duplicate alias %q for fields %q and %q in %s", wireKey, existing, field.Name(), descriptor.FullName())
		}
		wireKeys[wireKey] = string(field.Name())
	}
	return aliases, nil
}

func (g *MessageGenerator) getExtend(descriptor protoreflect.MessageDescriptor) (string, string, error) {
	opts := core.GetMessageOpts(descriptor, core.HasMessageOpt).GetOpt()
	extends := opts.GetExtends()
	if extends == "" {
		return "", "", nil
	}
	if !isValidExtendsRef(extends) {
		return "", "", fmt.Errorf("extends target not found: %s", extends)
	}
	if resolved := core.ResolveMessagePreferFile(g.allFiles, descriptor, extends); resolved != nil {
		if isWellKnownTypeName(string(resolved.FullName())) {
			return "", "", fmt.Errorf("extends target %s is a well-known type that is not generated for TypeScript", resolved.FullName())
		}
		if err := g.checkNamespaceShadow(descriptor, resolved); err != nil {
			return "", "", err
		}
		resolvedPkg := ""
		if pf := resolved.ParentFile(); pf != nil {
			resolvedPkg = string(pf.Package())
		}
		ownPkg := ""
		if pf := descriptor.ParentFile(); pf != nil {
			ownPkg = string(pf.Package())
		}
		if strings.Contains(extends, ".") || resolvedPkg == ownPkg {
			// Import by full name: the raw extends string may be a
			// nested-relative form ("Outer.Inner") that ImportType
			// cannot map on its own, and same-package targets must
			// stay local instead of self-importing the package file.
			// Single-segment cross-package names keep the legacy
			// lookup-based resolution below.
			imported := g.imports.ImportType(string(resolved.FullName()))
			return imported, ToInterfaceName(imported), nil
		}
		imported := g.imports.ImportType(extends)
		return imported, ToInterfaceName(imported), nil
	}
	if !strings.Contains(extends, ".") {
		if g.imports.HasLookup(extends) {
			// The base is a generated type in another package reached
			// through a lookup path, so its I<Name> interface exists in
			// that package module and the interface can extend it.
			imported := g.imports.ImportType(extends)
			return imported, ToInterfaceName(imported), nil
		}
		if g.imports.HasRawIdentifier(extends) {
			// Hand-written base supplied by a raw (f_opts).ts.import:
			// webpb did not generate it, so no I<Name> interface exists
			// to extend; the class still extends the imported name.
			return g.imports.ImportType(extends), "", nil
		}
		// Plain single-part bases without sub_values may be ambient globals
		// (e.g. AbstractClass, Custom) needing no import.
		if len(opts.GetSubValues()) == 0 {
			return g.imports.ImportType(extends), "", nil
		}
	}
	return "", "", fmt.Errorf("extends target not found: %s", extends)
}

func isValidExtendsRef(extends string) bool {
	if extends == "" {
		return false
	}
	if strings.HasPrefix(extends, ".") || strings.HasSuffix(extends, ".") || strings.Contains(extends, "..") {
		return false
	}
	for _, part := range strings.Split(extends, ".") {
		if part == "" {
			return false
		}
	}
	return true
}

// isWellKnownTypeName reports whether a full type name lives in a
// well-known google.protobuf package whose files TS generation skips.
func isWellKnownTypeName(fullName string) bool {
	return strings.HasPrefix(fullName, "google.protobuf.")
}

func (g *MessageGenerator) getSubType(descriptor protoreflect.MessageDescriptor) any {
	prop := core.GetMessageOpts(descriptor, core.HasMessageOpt).GetOpt().GetSubType()
	for _, field := range core.GetMemberFields(g.allFiles, descriptor) {
		if string(field.Name()) != prop {
			continue
		}
		if core.IsEnum(field) && !isWellKnownTypeName(string(field.Enum().FullName())) {
			return g.imports.ImportEnumType(string(field.Enum().FullName()))
		}
		if field.Kind() == protoreflect.StringKind {
			// String discriminators narrow the same way enum ones do:
			// the base is generic over string so children can extend
			// it with a literal type argument (`Base<"child">`).
			return "string"
		}
		return nil
	}
	return nil
}

func (g *MessageGenerator) getSubTypeProp(descriptor protoreflect.MessageDescriptor) string {
	return core.GetMessageOpts(descriptor, core.HasMessageOpt).GetOpt().GetSubType()
}

func (g *MessageGenerator) getSubValues(descriptor protoreflect.MessageDescriptor) ([]string, error) {
	// A subtype type argument is only emitted when it is assignable to
	// the base declaration's type parameter: enum references must belong
	// to the base discriminator enum, raw strings require a string
	// discriminator. Anything else (an unresolvable sub_value against an
	// enum base, a sub_value from a different enum, a base with no
	// discriminator) produced `Base<"foo">` on a non-generic or
	// enum-constrained base, which tsc rejects (TS2315/TS2344) even
	// though runtime dispatch by raw sub_value still works.
	var baseEnumFullName string
	baseIsString := false
	if extends := core.GetMessageOpts(descriptor, core.HasMessageOpt).GetOpt().GetExtends(); extends != "" {
		if base := core.ResolveMessagePreferFile(g.allFiles, descriptor, extends); base != nil {
			prop := core.GetMessageOpts(base, core.HasMessageOpt).GetOpt().GetSubType()
			for _, f := range core.GetMemberFields(g.allFiles, base) {
				if string(f.Name()) != prop {
					continue
				}
				if core.IsEnum(f) && !isWellKnownTypeName(string(f.Enum().FullName())) {
					baseEnumFullName = string(f.Enum().FullName())
				} else if f.Kind() == protoreflect.StringKind {
					baseIsString = true
				}
				break
			}
		}
	}
	var values []string
	for _, subValue := range core.GetMessageOpts(descriptor, core.HasMessageOpt).GetOpt().GetSubValues() {
		if valueDescriptor := core.ResolveEnumValue([]protoreflect.FileDescriptor{descriptor.ParentFile()}, subValue); valueDescriptor != nil {
			enum, ok := valueDescriptor.Parent().(protoreflect.EnumDescriptor)
			if !ok {
				if baseIsString {
					values = append(values, `"`+escapeTsStringContent(subValue)+`"`)
				}
				continue
			}
			if isWellKnownTypeName(string(enum.FullName())) {
				// Well-known enums are never imported (no generated
				// module) and the base discriminator renders opaque, so
				// there is no generic parameter to union against;
				// skip the entry rather than emit an uncompilable
				// extends clause.
				continue
			}
			if string(enum.FullName()) != baseEnumFullName {
				// The referenced enum is not the base discriminator
				// enum (or the base has no discriminator): a type
				// argument would violate the base constraint.
				continue
			}
			if err := g.checkNamespaceShadow(descriptor, enum); err != nil {
				return nil, err
			}
			// Emit the imported reference, not the raw sub_value: a
			// short form ("OtherKind.OK_A") names nothing in this file
			// when the enum lives in another package.
			ref := g.imports.ImportType(string(enum.FullName()))
			values = append(values, ref+"."+string(valueDescriptor.Name()))
			continue
		}
		if baseIsString {
			values = append(values, `"`+escapeTsStringContent(subValue)+`"`)
		}
	}
	return values, nil
}

func (g *MessageGenerator) getAliasMsgs(descriptor protoreflect.MessageDescriptor) []map[string]string {
	var aliasMsgs []map[string]string
	// Member fields cover augment-contributed and inherited fields, whose
	// nested messages also need fromAlias/toWebpbAlias conversion.
	for _, field := range core.GetAllFields(g.allFiles, descriptor) {
		value := field
		if field.IsMap() {
			value = core.GetMapValueDescriptor(field)
		}
		if !core.IsMessage(value) {
			continue
		}
		typ := g.toType(value, false)
		if typ == unknownType {
			continue
		}
		collection := "none"
		if field.IsMap() {
			collection = "map"
		} else if field.Cardinality() == protoreflect.Repeated {
			collection = "list"
		}
		aliasMsgs = append(aliasMsgs, map[string]string{
			"name":       string(field.Name()),
			"type":       typ,
			"collection": collection,
		})
	}
	sort.Slice(aliasMsgs, func(i, j int) bool {
		return aliasMsgs[i]["name"] < aliasMsgs[j]["name"]
	})
	return aliasMsgs
}

// getAliasBytes lists bytes fields whose wire (alias) form differs
// from the in-memory form: Uint8Array in the class, base64 string on
// the wire (the form Jackson and Go encoding/json produce). Scalar,
// repeated, and map-value bytes fields all convert in fromAlias /
// toWebpbAlias like nested message fields do.
func (g *MessageGenerator) getAliasBytes(descriptor protoreflect.MessageDescriptor) []map[string]string {
	var aliasBytes []map[string]string
	for _, field := range core.GetAllFields(g.allFiles, descriptor) {
		value := field
		if field.IsMap() {
			value = core.GetMapValueDescriptor(field)
		}
		if value.Kind() != protoreflect.BytesKind {
			continue
		}
		collection := "none"
		if field.IsMap() {
			collection = "map"
		} else if field.Cardinality() == protoreflect.Repeated {
			collection = "list"
		}
		aliasBytes = append(aliasBytes, map[string]string{
			"name":       string(field.Name()),
			"collection": collection,
		})
	}
	sort.Slice(aliasBytes, func(i, j int) bool {
		return aliasBytes[i]["name"] < aliasBytes[j]["name"]
	})
	return aliasBytes
}

func (g *MessageGenerator) getPath(descriptor protoreflect.MessageDescriptor, path string) (map[string]any, error) {
	if path == "" {
		return map[string]any{}, nil
	}
	group, err := commons.Of(path)
	if err != nil {
		return nil, err
	}
	if err := core.Validation(group, descriptor, g.allFiles); err != nil {
		return nil, err
	}
	// Generated TS builds query params as an object literal, where a
	// __proto__ key sets the prototype instead of emitting the param.
	// (The empty-value ?q= segment is rejected earlier by commons.Of,
	// shared by every generator.)
	for _, seg := range group.QuerySegments() {
		if seg.Key() == "__proto__" {
			return nil, fmt.Errorf("invalid query key %q in path for %s: dropped by TypeScript object literals, rename the query key", seg.Key(), descriptor.FullName())
		}
	}
	queries, err := g.getQueries(group)
	if err != nil {
		return nil, err
	}
	data := map[string]any{"raw": escapeTsStringContent(path), "url": g.formatURL(group)}
	if len(queries) > 0 {
		data["queries"] = queries
	}
	return data, nil
}

func (g *MessageGenerator) formatURL(group commons.SegmentGroup) string {
	var builder strings.Builder
	for _, segment := range group.PathSegments() {
		builder.WriteString(escapeTsTemplateContent(segment.Prefix()))
		builder.WriteString("${Webpb.encodePathSegment(")
		builder.WriteString(g.getter(segment.Value()))
		builder.WriteString(")}")
	}
	builder.WriteString(escapeTsTemplateContent(group.Suffix()))
	return builder.String()
}

func (g *MessageGenerator) getQueries(group commons.SegmentGroup) ([]map[string]string, error) {
	if len(group.QuerySegments()) == 0 {
		return nil, nil
	}
	var data []map[string]string
	var flagValues []string
	flagEntry := -1
	for _, seg := range group.QuerySegments() {
		value := `"` + escapeTsStringContent(seg.Value()) + `"`
		if seg.IsAccessor() {
			value = g.getter(seg.Value())
		} else {
			// Literal segments are URL text: Java and Go append them
			// raw, so %41 reaches the server as "A" and a raw '+'
			// form-decodes to a space. The TS query() helper would
			// percent-encode the literal again (%2541, %2B), so the
			// server would see different values per client. Decode
			// the literal once here; query() re-encodes canonically.
			decoded, err := decodeLiteralQueryValue(seg.Value())
			if err != nil {
				return nil, fmt.Errorf("invalid literal query value %q: %w", seg.Value(), err)
			}
			value = `"` + escapeTsStringContent(decoded) + `"`
		}
		if seg.Key() == "" {
			// Flag-only segments share the "" object key: one entry per
			// segment would let later entries overwrite earlier ones in
			// the generated params literal, dropping flags Go/Java emit.
			// Merge them into one array value; query() expands an array
			// under "" to one bare segment per element, and concat
			// flattens a repeated-field accessor value one level.
			flagValues = append(flagValues, value)
			if flagEntry < 0 {
				flagEntry = len(data)
				data = append(data, map[string]string{"key": "", "value": ""})
			}
			continue
		}
		data = append(data, map[string]string{"key": escapeTsStringContent(seg.Key()), "value": value})
	}
	if len(flagValues) > 1 {
		data[flagEntry]["value"] = "[].concat(" + strings.Join(flagValues, ", ") + ")"
	} else if len(flagValues) == 1 {
		data[flagEntry]["value"] = flagValues[0]
	}
	return data, nil
}

// decodeLiteralQueryValue decodes one literal query segment the way a
// form decoder reads the raw URL text Java/Go emit: %XX bytes and '+'
// as a space. Percent escapes that do not form valid UTF-8 text (for
// example %FF) have no string form the TS query() helper can
// re-encode to the same bytes, so they are rejected at generation.
func decodeLiteralQueryValue(value string) (string, error) {
	var b []byte
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '+':
			b = append(b, ' ')
		case '%':
			if i+2 >= len(value) {
				return "", fmt.Errorf("truncated percent escape")
			}
			hi, ok1 := fromHexDigit(value[i+1])
			lo, ok2 := fromHexDigit(value[i+2])
			if !ok1 || !ok2 {
				return "", fmt.Errorf("truncated percent escape")
			}
			b = append(b, hi<<4|lo)
			i += 2
		default:
			b = append(b, value[i])
		}
	}
	if !utf8.Valid(b) {
		return "", fmt.Errorf("percent escapes do not form valid UTF-8 text")
	}
	return string(b), nil
}

func fromHexDigit(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// getter renders a path placeholder against the live instance (`this`),
// not the constructor argument `p`: the generated webpbMeta closure runs
// after construction, so reading `p?.field` froze the path at create()
// time (later field mutation was invisible, and the fromAlias path that
// builds `new Cls()` then assigns fields rendered empty segments).
// The Go and Java runtimes both format paths from current field values.
func (g *MessageGenerator) getter(value string) string {
	if strings.Contains(value, ".") {
		return `Webpb.getter(this, "` + value + `")`
	}
	return "this." + value
}

func (g *MessageGenerator) getFields(descriptor protoreflect.MessageDescriptor) ([]map[string]any, error) {
	var fields []map[string]any
	fd := descriptor.ParentFile()
	mapping := core.ResolveTsValidationMapping(fd)
	decoratorsEnabled := core.ResolveTsValidationDecoratorsEnabled(fd)
	objectEnabled := core.ResolveTsValidationObjectEnabled(fd)
	appendField := func(field protoreflect.FieldDescriptor) error {
		// A field named constructor cannot be declared in a TS class, and
		// webpbMeta/toWebpbAlias collide with generated members. The TS
		// runtime also drops __proto__/constructor/prototype keys in
		// assign/toAlias, so those field names would silently lose data.
		if name := string(field.Name()); name == "constructor" || name == "webpbMeta" || name == "toWebpbAlias" || name == "__proto__" || name == "prototype" {
			return fmt.Errorf("invalid TypeScript field name %q in %s: collides with generated members, rename the proto field", name, descriptor.FullName())
		}
		// Omitted fields are still declared on the TS class/interface
		// (unlike Java/Go, where they do not exist), so a kept field
		// reusing an ancestor's omitted name with a different type
		// makes the subclass interface/class redeclaration
		// incompatible with the inherited declaration (TS2430/TS2416).
		// Same-type redeclaration stays compatible and is allowed.
		for _, ancestor := range core.GetExtendedMessagesIn(g.allFiles, descriptor) {
			for i := 0; i < ancestor.Fields().Len(); i++ {
				ancestorField := ancestor.Fields().Get(i)
				if string(ancestorField.Name()) != string(field.Name()) {
					continue
				}
				if !core.GetFieldOpts(ancestorField, core.HasFieldOpt).GetOpt().GetOmitted() {
					continue
				}
				if g.getFieldType(ancestorField) != g.getFieldType(field) {
					return fmt.Errorf("invalid TypeScript field name %q in %s: reuses omitted field %s from %s with a different type, rename one of the fields", field.Name(), descriptor.FullName(), ancestorField.FullName(), ancestor.FullName())
				}
			}
		}
		refField := field
		if field.IsMap() {
			refField = core.GetMapValueDescriptor(field)
		}
		if ref := core.GetGenericDescriptor(refField); ref != nil && !isWellKnownTypeName(string(ref.FullName())) {
			if err := g.checkNamespaceShadow(descriptor, ref); err != nil {
				return err
			}
		}
		var decorators []string
		if valid := core.GetFieldValidation(field); valid != nil {
			if err := core.ValidateFieldValidation(field, valid); err != nil {
				return err
			}
			if decoratorsEnabled {
				if err := core.ValidateTsValidationMapping(mapping); err != nil {
					return err
				}
				decorators = core.RenderTsFieldValidation(field, valid, mapping)
			}
		}
		var validationRule string
		if objectEnabled {
			if rule := core.TsValidationRule(core.GetFieldValidation(field)); rule != nil {
				validationRule = core.FormatTsValidationRule(rule)
			}
		}
		if len(decorators) > 0 {
			names := tsDecoratorNames(decorators)
			for _, name := range names {
				if g.decoratorNameClashes(name, descriptor) {
					return fmt.Errorf("invalid TypeScript validation decorator %q for field %q in %s: collides with a generated type name, rename the proto type", name, field.Name(), descriptor.FullName())
				}
				if g.imports.locals == nil {
					g.imports.locals = map[string]struct{}{}
				}
				if g.imports.decoratorNames == nil {
					g.imports.decoratorNames = map[string]struct{}{}
				}
				g.imports.locals[name] = struct{}{}
				g.imports.decoratorNames[name] = struct{}{}
			}
			g.imports.AddRawImport(`import { ` + strings.Join(names, ", ") + ` } from "class-validator";`)
		}
		data := map[string]any{
			"type":     g.getFieldType(field),
			"name":     string(field.Name()),
			"optional": field.Cardinality() != protoreflect.Required && field.Cardinality() != protoreflect.Repeated,
			// Templates must distinguish "no default" from a default that
			// is falsy in Go templates (0, false): presence is tracked
			// separately from the rendered literal.
			"hasDefault": false,
			"collection": "none",
			"decorators": decorators,
			"validation": validationRule,
		}
		if field.IsMap() {
			data["collection"] = "map"
		} else if field.Cardinality() == protoreflect.Repeated {
			data["collection"] = "list"
		}
		if field.HasDefault() {
			data["hasDefault"] = true
			value := field.Default()
			switch field.Kind() {
			case protoreflect.StringKind:
				data["default"] = `"` + escapeTsStringContent(value.String()) + `"`
			case protoreflect.BoolKind:
				data["default"] = value.Bool()
			case protoreflect.FloatKind, protoreflect.DoubleKind:
				data["default"] = formatTsFloatDefault(value.Float(), field.Kind())
			case protoreflect.BytesKind:
				parts := make([]string, len(value.Bytes()))
				for i, b := range value.Bytes() {
					parts[i] = strconv.Itoa(int(b))
				}
				data["default"] = "new Uint8Array([" + strings.Join(parts, ", ") + "])"
			case protoreflect.EnumKind:
				// protoreflect Value.Int() panics on enum-kind values; the
				// numeric default is value.Enum(). Cross-file enum types are
				// placeholders with no values/options, so resolve the real
				// enum descriptor before ByNumber/IsStringValue lookups.
				enumDesc := field.Enum()
				if resolved := core.ResolveEnum(g.allFiles, string(enumDesc.FullName())); resolved != nil {
					enumDesc = resolved
				}
				defaultNumber := core.EnumDefaultNumber(field, enumDesc)
				if core.IsStringValue(enumDesc) && !isWellKnownTypeName(string(enumDesc.FullName())) {
					if enumValue := enumDesc.Values().ByNumber(defaultNumber); enumValue != nil {
						ref := g.imports.ImportType(string(enumDesc.FullName()))
						if EnumUsesJsDts(enumDesc.ParentFile(), enumDesc) {
							// js_dts enums are type-only in the main file:
							// the .d.ts declares the enum, the .js carries
							// only the Values arrays, so Ref.MEMBER has no
							// runtime value to read. Emit the wire string
							// asserted to the enum type instead.
							wire := string(enumValue.Name())
							if s, ok := core.EnumValueString(enumValue); ok {
								wire = s
							}
							data["default"] = `"` + escapeTsStringContent(wire) + `" as ` + ref
						} else {
							data["default"] = ref + "." + string(enumValue.Name())
						}
					} else {
						data["default"] = int64(defaultNumber)
					}
				} else {
					data["default"] = int64(defaultNumber)
				}
			case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
				if g.int64AsString(field) {
					data["default"] = strconv.Quote(strconv.FormatInt(value.Int(), 10))
				} else {
					data["default"] = value.Int()
				}
			case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
				if g.int64AsString(field) {
					data["default"] = strconv.Quote(strconv.FormatUint(value.Uint(), 10))
				} else {
					data["default"] = value.Uint()
				}
			case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
				data["default"] = value.Uint()
			default:
				data["default"] = value.Int()
			}
		}
		fields = append(fields, data)
		return nil
	}
	for i := 0; i < descriptor.Fields().Len(); i++ {
		if err := appendField(descriptor.Fields().Get(i)); err != nil {
			return nil, err
		}
	}
	for _, field := range core.GetAugmentFields(g.allFiles, descriptor) {
		if err := appendField(field); err != nil {
			return nil, err
		}
	}
	return fields, nil
}

func (g *MessageGenerator) getFieldType(field protoreflect.FieldDescriptor) string {
	if field.IsMap() {
		key := core.GetMapKeyDescriptor(field)
		value := core.GetMapValueDescriptor(field)
		keyType := g.toType(key, false)
		if key.Kind() == protoreflect.BoolKind {
			// Record<boolean, V> fails strict tsc (boolean is not a valid
			// Record key); JS object keys are strings anyway (fromAlias
			// mapValues keys are "true"/"false"), so render string.
			keyType = "string"
		}
		return "Record<" + keyType + ", " + g.toType(value, true) + ">"
	}
	if field.Cardinality() == protoreflect.Repeated {
		return g.toType(field, true) + "[]"
	}
	return g.toType(field, true)
}

func (g *MessageGenerator) toType(field protoreflect.FieldDescriptor, toI bool) string {
	if field.Kind() == protoreflect.Int64Kind || field.Kind() == protoreflect.Sint64Kind || field.Kind() == protoreflect.Sfixed64Kind || field.Kind() == protoreflect.Fixed64Kind || field.Kind() == protoreflect.Uint64Kind {
		if g.int64AsString(field) {
			return "string"
		}
	}
	if typ, ok := tsPrimitiveTypes[field.Kind()]; ok {
		return typ
	}
	fullName := core.GetFieldTypeFullName(field)
	// Well-known types (google.protobuf.*) are never emitted as TS
	// files (shouldIgnore skips their packages), so importing them
	// would reference a module that generation never produces.
	// Like google.protobuf.Any, render them as opaque unknown.
	if isWellKnownTypeName(fullName) {
		return unknownType
	}
	if core.IsEnum(field) {
		return g.imports.ImportEnumType(fullName)
	}
	typeName := fullName
	if toI && core.IsMessage(field) {
		typeName = ToInterfaceName(fullName)
	}
	return g.imports.ImportType(typeName)
}

var tsDecoratorNamePattern = regexp.MustCompile(`^@([A-Za-z0-9_]+)`)

func tsDecoratorNames(decorators []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, d := range decorators {
		m := tsDecoratorNamePattern.FindStringSubmatch(strings.TrimSpace(d))
		if len(m) != 2 {
			continue
		}
		if _, ok := seen[m[1]]; ok {
			continue
		}
		seen[m[1]] = struct{}{}
		out = append(out, m[1])
	}
	sort.Strings(out)
	return out
}

// decoratorNameClashes reports whether a class-validator decorator
// import binding would collide with a name already declared in the
// generated module: a top-level type (imports.locals), a type nested
// at any depth in the descriptor's file (its simple name shadows the
// import inside its enclosing namespace), or an already-registered
// import binding. Emitting both is a TS2440/TS2300 compile error.
func (g *MessageGenerator) decoratorNameClashes(name string, descriptor protoreflect.MessageDescriptor) bool {
	if _, ok := g.imports.decoratorNames[name]; ok {
		return false
	}
	if _, ok := g.imports.locals[name]; ok {
		return true
	}
	for _, entry := range g.imports.typeImports {
		for _, n := range entry.names {
			if n == name {
				return true
			}
		}
	}
	for _, entry := range g.imports.imported {
		if entry.name == name {
			return true
		}
	}
	fd := descriptor.ParentFile()
	if fd == nil {
		return false
	}
	if g.decFileNames == nil {
		g.decFileNames = map[string]struct{}{}
		enumGen := NewEnumGenerator(fd)
		var walk func(m protoreflect.MessageDescriptor)
		walk = func(m protoreflect.MessageDescriptor) {
			g.decFileNames[string(m.Name())] = struct{}{}
			g.decFileNames["I"+string(m.Name())] = struct{}{}
			for i := 0; i < m.Enums().Len(); i++ {
				for _, derived := range tsEnumDerivedNames(enumGen, m.Enums().Get(i)) {
					g.decFileNames[derived] = struct{}{}
				}
			}
			for i := 0; i < m.Messages().Len(); i++ {
				walk(m.Messages().Get(i))
			}
		}
		for i := 0; i < fd.Messages().Len(); i++ {
			walk(fd.Messages().Get(i))
		}
		for i := 0; i < fd.Enums().Len(); i++ {
			for _, derived := range tsEnumDerivedNames(enumGen, fd.Enums().Get(i)) {
				g.decFileNames[derived] = struct{}{}
			}
		}
	}
	_, ok := g.decFileNames[name]
	return ok
}

// checkNamespaceShadow rejects a type reference emitted inside a
// nested message when an enclosing namespace declares a member whose
// name matches the first segment of the referenced type's relative
// name: TypeScript resolves the bare name to the nested member,
// silently changing the field type (e.g. Outer.Inner.kind intended
// as top-level Kind renders as Outer.Kind). There is no qualifier
// for the top-level name from inside the namespace, so reject it.
func (g *MessageGenerator) checkNamespaceShadow(descriptor, referenced protoreflect.Descriptor) error {
	if descriptor == nil || referenced == nil {
		return nil
	}
	full := string(referenced.FullName())
	pkg := ""
	if pf := referenced.ParentFile(); pf != nil {
		pkg = string(pf.Package())
	} else if g.imports != nil {
		pkg = g.imports.typePackages[full]
	}
	rel := strings.TrimPrefix(full, pkg+".")
	first := strings.Split(rel, ".")[0]
	candidates := map[string]struct{}{first: {}}
	if _, isMsg := referenced.(protoreflect.MessageDescriptor); isMsg && !strings.Contains(rel, ".") {
		candidates["I"+first] = struct{}{}
	}
	fd := descriptor.ParentFile()
	var enumGen *EnumGenerator
	if fd != nil {
		enumGen = NewEnumGenerator(fd)
	}
	for ancestor, ok := descriptor.Parent().(protoreflect.MessageDescriptor); ok; ancestor, ok = ancestor.Parent().(protoreflect.MessageDescriptor) {
		shadowNames := map[string]struct{}{}
		for i := 0; i < ancestor.Messages().Len(); i++ {
			member := ancestor.Messages().Get(i)
			if member.IsMapEntry() || core.IsAugmentMessage(member) {
				continue
			}
			shadowNames[string(member.Name())] = struct{}{}
			shadowNames["I"+string(member.Name())] = struct{}{}
		}
		for i := 0; i < ancestor.Enums().Len(); i++ {
			enumDesc := ancestor.Enums().Get(i)
			shadowNames[string(enumDesc.Name())] = struct{}{}
			if enumGen != nil {
				for _, derived := range tsEnumDerivedNames(enumGen, enumDesc) {
					shadowNames[derived] = struct{}{}
				}
			}
		}
		for candidate := range candidates {
			if _, hit := shadowNames[candidate]; !hit {
				continue
			}
			// The referenced type may itself be that nested member (or
			// live under it): then the bare name resolves correctly.
			isMember := false
			for i := 0; i < ancestor.Messages().Len() && !isMember; i++ {
				m := ancestor.Messages().Get(i)
				if string(m.FullName()) == full || strings.HasPrefix(full, string(m.FullName())+".") {
					isMember = true
				}
			}
			for i := 0; i < ancestor.Enums().Len() && !isMember; i++ {
				if string(ancestor.Enums().Get(i).FullName()) == full {
					isMember = true
				}
			}
			if isMember {
				continue
			}
			return fmt.Errorf("TypeScript type %s referenced from %s is shadowed by a nested type named %q in an enclosing namespace, rename the nested type", full, descriptor.FullName(), candidate)
		}
	}
	return nil
}

// formatTsFloatDefault renders a float field default as a TS literal.
// protoreflect Value.Int() panics on float kinds, so defaults must use
// Float() here; endless values map to the TS Infinity/NaN identifiers.
func formatTsFloatDefault(f float64, kind protoreflect.Kind) string {
	if math.IsInf(f, 1) {
		return "Infinity"
	}
	if math.IsInf(f, -1) {
		return "-Infinity"
	}
	if math.IsNaN(f) {
		return "NaN"
	}
	bitSize := 64
	if kind == protoreflect.FloatKind {
		bitSize = 32
	}
	return strconv.FormatFloat(f, 'g', -1, bitSize)
}

func (g *MessageGenerator) checkNamespaceCollisions(descriptor protoreflect.MessageDescriptor) error {
	seen := map[string]string{}
	register := func(name, owner string) error {
		if existing, ok := seen[name]; ok && existing != owner {
			return fmt.Errorf("duplicate TypeScript name %q for %s and %s in namespace %s", name, existing, owner, descriptor.FullName())
		}
		seen[name] = owner
		return nil
	}
	for i := 0; i < descriptor.Messages().Len(); i++ {
		msg := descriptor.Messages().Get(i)
		if msg.IsMapEntry() || core.IsAugmentMessage(msg) {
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
		if pf := descriptor.ParentFile(); pf != nil && core.ResolveTsValidationObjectEnabled(pf) {
			for _, field := range core.GetMemberFields(g.allFiles, msg) {
				if core.TsValidationRule(core.GetFieldValidation(field)) != nil {
					if err := register(name+"Validation", owner); err != nil {
						return err
					}
					break
				}
			}
		}
	}
	enumGen := NewEnumGenerator(descriptor.ParentFile())
	for i := 0; i < descriptor.Enums().Len(); i++ {
		enum := descriptor.Enums().Get(i)
		for _, derived := range tsEnumDerivedNames(enumGen, enum) {
			if err := register(derived, string(enum.FullName())); err != nil {
				return err
			}
		}
	}
	return nil
}

// orderMessagesByExtends stable-sorts sibling messages so a message
// whose extends target (its own, or any nested descendant's) resolves
// to a sibling listed later is emitted after that sibling: a TS class
// `extends` clause evaluates at definition time, so the forward form
// is TS2449 at compile time and a TDZ ReferenceError in emitted JS.
// Cycles keep declaration order here and are rejected downstream by
// core.CheckDuplicatedFields.
func orderMessagesByExtends(msgs []protoreflect.MessageDescriptor, all []protoreflect.FileDescriptor) []protoreflect.MessageDescriptor {
	if len(msgs) < 2 {
		return msgs
	}
	inList := map[string]struct{}{}
	for _, m := range msgs {
		inList[string(m.FullName())] = struct{}{}
	}
	// listAncestor returns the listed ancestor of desc (desc itself when
	// listed, else the nearest listed enclosing message), or "".
	listAncestor := func(desc protoreflect.MessageDescriptor) string {
		for cur := desc; cur != nil; {
			if _, ok := inList[string(cur.FullName())]; ok {
				return string(cur.FullName())
			}
			parent, ok := cur.Parent().(protoreflect.MessageDescriptor)
			if !ok {
				return ""
			}
			cur = parent
		}
		return ""
	}
	deps := map[string]map[string]struct{}{}
	for _, m := range msgs {
		self := string(m.FullName())
		for _, desc := range core.ResolveNestedTypes(m) {
			msgDesc, ok := desc.(protoreflect.MessageDescriptor)
			if !ok {
				continue
			}
			extends := core.GetMessageOpts(msgDesc, core.HasMessageOpt).GetOpt().GetExtends()
			if extends == "" {
				continue
			}
			resolved := core.ResolveMessagePreferFile(all, desc, extends)
			if resolved == nil {
				continue
			}
			if dep := listAncestor(resolved); dep != "" && dep != self {
				if deps[self] == nil {
					deps[self] = map[string]struct{}{}
				}
				deps[self][dep] = struct{}{}
			}
		}
	}
	if len(deps) == 0 {
		return msgs
	}
	emitted := map[string]struct{}{}
	var out []protoreflect.MessageDescriptor
	for len(out) < len(msgs) {
		progressed := false
		for _, m := range msgs {
			name := string(m.FullName())
			if _, done := emitted[name]; done {
				continue
			}
			ready := true
			for dep := range deps[name] {
				if _, done := emitted[dep]; !done {
					ready = false
					break
				}
			}
			if ready {
				emitted[name] = struct{}{}
				out = append(out, m)
				progressed = true
			}
		}
		if !progressed {
			for _, m := range msgs {
				if _, done := emitted[string(m.FullName())]; !done {
					out = append(out, m)
				}
			}
			break
		}
	}
	return out
}

func (g *MessageGenerator) getNestedMessages(descriptor protoreflect.MessageDescriptor, level int) ([]string, error) {
	engine, err := sharedTSEngine()
	if err != nil {
		return nil, err
	}
	// Nested types share the parent's namespace scope: a nested enum's
	// derived alias (EnumKind for const enum Kind) must not repeat a
	// nested message name (or another derived name) in the same scope.
	if err := g.checkNamespaceCollisions(descriptor); err != nil {
		return nil, err
	}
	var nested []string
	var siblings []protoreflect.MessageDescriptor
	for i := 0; i < descriptor.Messages().Len(); i++ {
		msg := descriptor.Messages().Get(i)
		// Skip map entries by descriptor flag, not by guessed name: protoc
		// PascalCases snake_case field names (status_by_code ->
		// StatusByCodeEntry), which a Capitalize(field)+"Entry" guess misses.
		if msg.IsMapEntry() || core.IsAugmentMessage(msg) {
			continue
		}
		siblings = append(siblings, msg)
	}
	for _, msg := range orderMessagesByExtends(siblings, g.allFiles) {
		// Nested messages bypass the top-level Generate checks; apply the
		// same augment/duplicate/alias-reserve validation here.
		if err := core.CheckAugmentTarget(g.allFiles, msg); err != nil {
			return nil, err
		}
		if err := core.CheckDuplicatedFields(g.allFiles, msg); err != nil {
			return nil, err
		}
		if err := core.CheckAliasReserve(g.allFiles, msg); err != nil {
			return nil, err
		}
		content, err := g.generate(func() (map[string]any, error) {
			return g.getMessageData(msg, level)
		}, "nested.message", level, engine)
		if err != nil {
			return nil, err
		}
		nested = append(nested, content)
	}
	for i := 0; i < descriptor.Enums().Len(); i++ {
		enumDescriptor := descriptor.Enums().Get(i)
		if err := validateTsTypeName(string(enumDescriptor.Name())); err != nil {
			return nil, err
		}
		if err := validateTsEnumValues(enumDescriptor); err != nil {
			return nil, err
		}
		enumGen := NewEnumGenerator(descriptor.ParentFile())
		if err := enumGen.validateEmitMode(enumDescriptor); err != nil {
			return nil, err
		}
		enumGen.stringValue = core.IsStringValue(enumDescriptor)
		content, err := g.generate(func() (map[string]any, error) {
			return enumGen.enumTemplateData(enumDescriptor), nil
		}, "enum", level, engine)
		if err != nil {
			return nil, err
		}
		nested = append(nested, content)
	}
	return nested, nil
}
