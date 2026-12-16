package javagen

import (
	"encoding/base64"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"github.com/jinganix/webpb/plugin/internal/commons"
	"github.com/jinganix/webpb/plugin/internal/core"
	"google.golang.org/protobuf/reflect/protoreflect"
)

var javaPrimitiveTypes = map[protoreflect.Kind]string{
	protoreflect.BoolKind:     "Boolean",
	protoreflect.BytesKind:    "byte[]",
	protoreflect.DoubleKind:   "Double",
	protoreflect.Fixed32Kind:  "Integer",
	protoreflect.Fixed64Kind:  "Long",
	protoreflect.FloatKind:    "Float",
	protoreflect.Int32Kind:    "Integer",
	protoreflect.Int64Kind:    "Long",
	protoreflect.Sfixed32Kind: "Integer",
	protoreflect.Sfixed64Kind: "Long",
	protoreflect.Sint32Kind:   "Integer",
	protoreflect.Sint64Kind:   "Long",
	protoreflect.StringKind:   "String",
	protoreflect.Uint32Kind:   "Integer",
	protoreflect.Uint64Kind:   "Long",
}

// MessageGenerator generates Java message classes.
type MessageGenerator struct {
	fileDescriptor protoreflect.FileDescriptor
	allFiles       []protoreflect.FileDescriptor
	imports        *Imports
	webpbOpts      *webpb.JavaFileOpts
	fileOpts       *webpb.JavaFileOpts
}

// NewMessageGenerator creates a message generator.
func NewMessageGenerator(fd protoreflect.FileDescriptor, allFiles []protoreflect.FileDescriptor) (*MessageGenerator, error) {
	lookup, err := GetLookup(fd)
	if err != nil {
		return nil, err
	}
	return &MessageGenerator{
		fileDescriptor: fd,
		allFiles:       allFiles,
		imports:        NewImports(GetJavaPackage(fd), lookup, fd, allFiles),
		webpbOpts:      core.GetWebpbFileOpts(fd, core.HasFileJava).GetJava(),
		fileOpts:       core.GetFileOpts(fd, core.HasFileJava).GetJava(),
	}, nil
}

// Generate generates Java source for a message.
func (g *MessageGenerator) Generate(descriptor protoreflect.MessageDescriptor) (string, error) {
	if core.IsAugmentMessage(descriptor) {
		if err := core.CheckAugmentMessage(g.allFiles, descriptor); err != nil {
			return "", err
		}
		return "", nil
	}
	engine, err := sharedJavaEngine()
	if err != nil {
		return "", err
	}
	return g.generate(func() (map[string]any, error) {
		if err := core.CheckAugmentTarget(g.allFiles, descriptor); err != nil {
			return nil, err
		}
		if err := core.CheckDuplicatedFields(g.allFiles, descriptor); err != nil {
			return nil, err
		}
		if err := core.CheckAliasReserve(g.allFiles, descriptor); err != nil {
			return nil, err
		}
		data, err := g.getMessageData(descriptor, 0)
		if err != nil {
			return nil, err
		}
		data["filename"] = descriptor.ParentFile().Path()
		data["package"] = GetJavaPackage(g.fileDescriptor)
		data["imports"] = g.imports.ToList()
		return data, nil
	}, "message", 0, engine)
}

func (g *MessageGenerator) generate(supplier func() (map[string]any, error), tmpl string, level int, engine interface {
	Process(string, map[string]any) (string, error)
}) (string, error) {
	data, err := supplier()
	if err != nil {
		return "", err
	}
	content, err := engine.Process(tmpl, data)
	if err != nil {
		return "", err
	}
	content = normalizeJavaTemplateOutput(content)
	re := regexp.MustCompile(`(?m)^(.+)$`)
	indent := strings.Repeat(" ", level*2)
	return re.ReplaceAllString(content, indent+"$1"), nil
}

func normalizeJavaTemplateOutput(content string) string {
	// One blank line after imports before type declaration or annotations.
	content = regexp.MustCompile(`(?m)((?:^import .+;\n)+)\n{3,}((?:@|public ))`).ReplaceAllString(content, "$1\n\n$2")
	// One blank line before annotations and nested type declarations.
	content = regexp.MustCompile(`\n{3,}(  @)`).ReplaceAllString(content, "\n\n$1")
	// One blank line before top-level type declarations and members.
	content = regexp.MustCompile(`\n{3,}(public (?:class|enum))`).ReplaceAllString(content, "\n\n$1")
	content = regexp.MustCompile(`\n{3,}(  (?:public|private) )`).ReplaceAllString(content, "\n\n$1")
	for strings.Contains(content, "\n\n  }\n") {
		content = strings.ReplaceAll(content, "\n\n  }\n", "\n  }\n")
	}
	for strings.Contains(content, "\n\n}\n") {
		content = strings.ReplaceAll(content, "\n\n}\n", "\n}\n")
	}
	return content
}

func (g *MessageGenerator) getMessageData(descriptor protoreflect.MessageDescriptor, level int) (map[string]any, error) {
	if err := validateJavaIdentifier("type", string(descriptor.Name())); err != nil {
		return nil, err
	}
	opts := core.GetMessageOpts(descriptor, core.HasMessageOpt).GetOpt()
	if err := core.ValidateHTTPMethod(opts.GetMethod()); err != nil {
		return nil, err
	}
	if err := core.ValidateContext(opts.GetContext()); err != nil {
		return nil, err
	}
	// Reject unbalanced braces at codegen like the Go/TS generators, instead
	// of deferring to a generic runtime "Invalid meta" failure.
	normalizedPath := core.Normalize(opts.GetPath())
	group, err := commons.Of(normalizedPath)
	if err != nil {
		return nil, err
	}
	if err := core.Validation(group, descriptor, g.allFiles); err != nil {
		return nil, err
	}
	annos, err := g.getMessageAnnotations(descriptor)
	if err != nil {
		return nil, err
	}
	extend, err := g.getExtend(descriptor)
	if err != nil {
		return nil, err
	}
	implements, err := g.getImplements(descriptor)
	if err != nil {
		return nil, err
	}
	webpbMeta, err := g.imports.ImportClassOrInterface("WebpbMeta")
	if err != nil {
		return nil, err
	}
	fields, err := g.getFields(descriptor)
	if err != nil {
		return nil, err
	}
	nestedMsgs, err := g.getNestedMessages(descriptor, level+1)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"msgAnnos":   annos,
		"className":  string(descriptor.Name()),
		"extend":     extend,
		"implements": implements,
		// Templates embed these in Java string literals; escape backslash,
		// quote and control chars so a path like /a\b keeps its backslash
		// instead of becoming a \b escape in the generated source.
		// Uppercase like the other generators: the annotation
		// processor splices this into RequestMethod.<METHOD>.
		"method":     core.EscapeJavaStringContent(strings.ToUpper(opts.GetMethod())),
		"context":    core.EscapeJavaStringContent(core.Normalize(opts.GetContext())),
		"path":       core.EscapeJavaStringContent(normalizedPath),
		"webpbMeta":  webpbMeta,
		"fields":     fields,
		"nestedMsgs": nestedMsgs,
		"genSetter":  javaGenSetterOrDefault(g.webpbOpts),
		"genGetter":  javaGenGetterOrDefault(g.webpbOpts),
	}, nil
}

func (g *MessageGenerator) getMessageAnnotations(descriptor protoreflect.MessageDescriptor) ([]string, error) {
	filter := NewAnnotationDistinctFilter(g.imports, g.webpbOpts.GetRepeatableAnnotation())
	var annos []string
	for _, src := range [][]string{
		core.GetMessageOpts(descriptor, core.HasMessageJava).GetJava().GetAnnotation(),
		g.fileOpts.GetAnnotation(),
		g.webpbOpts.GetAnnotation(),
		g.getSubValueAnnotations(descriptor),
	} {
		for _, anno := range src {
			imported, err := g.imports.ImportAnnotation(anno)
			if err != nil {
				return nil, err
			}
			allow, err := filter.Allow(imported)
			if err != nil {
				return nil, err
			}
			if allow {
				annos = append(annos, imported)
			}
		}
	}
	return annos, nil
}

// baseDiscriminatorField returns the base message's sub_type field. A plain
// string field carries the literal sub_value on the wire (like the Go
// registry and the TS fromAliases table), so a dotted value that happens to
// name an enum member must not be resolved to that member's number or name.
func (g *MessageGenerator) baseDiscriminatorField(descriptor protoreflect.MessageDescriptor) protoreflect.FieldDescriptor {
	opts := core.GetMessageOpts(descriptor, core.HasMessageOpt).GetOpt()
	if opts.GetExtends() == "" {
		return nil
	}
	base := core.ResolveMessagePreferFile(g.allFiles, descriptor, opts.GetExtends())
	if base == nil {
		return nil
	}
	prop := core.GetMessageOpts(base, core.HasMessageOpt).GetOpt().GetSubType()
	for _, field := range core.GetMemberFields(g.allFiles, base) {
		if string(field.Name()) == prop {
			return field
		}
	}
	return nil
}

func (g *MessageGenerator) getSubValueAnnotations(descriptor protoreflect.MessageDescriptor) []string {
	var result []string
	discriminator := g.baseDiscriminatorField(descriptor)
	for _, subValue := range core.GetMessageOpts(descriptor, core.HasMessageOpt).GetOpt().GetSubValues() {
		if discriminator == nil || discriminator.Kind() == protoreflect.StringKind {
			result = append(result, `@WebpbSubValue("`+core.EscapeJavaStringContent(subValue)+`")`)
			continue
		}
		var valueDescriptor protoreflect.EnumValueDescriptor
		if strings.Contains(subValue, ".") {
			valueDescriptor = core.ResolveEnumValue([]protoreflect.FileDescriptor{descriptor.ParentFile()}, subValue)
		} else if core.IsEnum(discriminator) && discriminator.Enum() != nil {
			// A bare member name resolves against the base discriminator
			// enum, not against every enum in the request.
			enum := discriminator.Enum()
			if resolved := core.ResolveEnum(g.allFiles, string(enum.FullName())); resolved != nil {
				enum = resolved
			}
			valueDescriptor = enum.Values().ByName(protoreflect.Name(subValue))
		}
		if valueDescriptor == nil {
			result = append(result, `@WebpbSubValue("`+core.EscapeJavaStringContent(subValue)+`")`)
			continue
		}
		if enum, ok := valueDescriptor.Parent().(protoreflect.EnumDescriptor); ok && core.IsStringValue(enum) {
			// String-valued enums put the wire string (not the number or
			// member name) on the wire. Registering the numeric/name form
			// left Java unable to dispatch a subtype from alias data,
			// while Go and TS register the wire value.
			wire := string(valueDescriptor.Name())
			if explicit, declared := core.EnumValueString(valueDescriptor); declared {
				wire = explicit
			}
			result = append(result, `@WebpbSubValue("`+core.EscapeJavaStringContent(wire)+`")`)
			continue
		}
		result = append(result,
			fmt.Sprintf(`@WebpbSubValue("%d")`, int32(valueDescriptor.Number())),
			fmt.Sprintf(`@WebpbSubValue("%s")`, valueDescriptor.Name()),
		)
	}
	return result
}

func (g *MessageGenerator) getExtend(descriptor protoreflect.MessageDescriptor) (any, error) {
	opts := core.GetMessageOpts(descriptor, core.HasMessageOpt).GetOpt()
	if opts.GetExtends() == "" {
		return nil, nil
	}
	extends := opts.GetExtends()
	// Well-known types are final classes in protobuf-java and are not
	// generated as webpb types; extending one cannot compile.
	if resolved := core.ResolveMessage(g.allFiles, extends); resolved != nil && strings.HasPrefix(string(resolved.FullName()), "google.protobuf.") {
		return nil, fmt.Errorf("extends target %s is a well-known type that cannot be extended in generated Java", resolved.FullName())
	}
	if !strings.Contains(extends, ".") {
		// Single-segment names keep the historical import-lookup
		// resolution (longest matching Java path wins when several
		// imported files define the same simple name). Only when the
		// lookup misses — the target lives in a file this file does
		// not import — fall back to resolving across the whole request.
		if imported, err := g.imports.ImportClassOrInterface(extends); err == nil {
			return imported, nil
		}
		if resolved := core.ResolveMessage(g.allFiles, extends); resolved != nil {
			return g.imports.ImportGenericDescriptor(resolved)
		}
		return g.imports.ImportClassOrInterface(extends)
	}
	// Dotted names resolve by suffix through the import closure first,
	// then across every file in the request.
	if descriptor.ParentFile() != nil {
		if resolved := core.ResolveMessage([]protoreflect.FileDescriptor{descriptor.ParentFile()}, extends); resolved != nil {
			return g.imports.ImportGenericDescriptor(resolved)
		}
	}
	if resolved := core.ResolveMessage(g.allFiles, extends); resolved != nil {
		return g.imports.ImportGenericDescriptor(resolved)
	}
	return g.imports.ImportClassOrInterface(extends)
}

// dedupeImplements drops duplicate interface entries (by base type
// name, ignoring type arguments) while preserving order: the
// generated WebpbMessage/Enumeration seed already occupies its slot,
// so a repeated entry would emit `implements X, X`, which javac
// rejects as a duplicate interface.
// implementsSelfPart reports whether a rendered implements entry names
// the type being generated itself by simple name (`class A implements A`
// or a same-simple-name import): javac rejects both, so generation must
// reject instead of emitting uncompilable code.
func implementsSelfPart(imported, own string) bool {
	base := strings.TrimSpace(strings.SplitN(imported, "<", 2)[0])
	if i := strings.LastIndex(base, "."); i >= 0 {
		base = base[i+1:]
	}
	return base == own
}

func dedupeImplements(values []string) []string {
	seen := map[string]struct{}{}
	out := values[:0]
	for _, value := range values {
		key := strings.TrimSpace(strings.SplitN(value, "<", 2)[0])
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, value)
	}
	return out
}

func (g *MessageGenerator) getImplements(descriptor protoreflect.MessageDescriptor) ([]string, error) {
	opts := core.GetMessageOpts(descriptor, core.HasMessageOpt).GetOpt()
	webpbMessage, err := g.imports.ImportClassOrInterface("WebpbMessage")
	if err != nil {
		return nil, err
	}
	values := []string{webpbMessage}
	for _, impl := range opts.GetImplements() {
		imported, err := g.imports.ImportClassOrInterface(impl)
		if err != nil {
			return nil, err
		}
		if implementsSelfPart(imported, string(descriptor.Name())) {
			return nil, fmt.Errorf("message %s implements itself (%s), remove the self-reference from implements", descriptor.FullName(), impl)
		}
		values = append(values, imported)
	}
	return dedupeImplements(values), nil
}

func (g *MessageGenerator) getFields(descriptor protoreflect.MessageDescriptor) ([]map[string]any, error) {
	autoAliases := core.GetAutoAliases(g.allFiles, descriptor)
	fields := core.GetMemberFields(g.allFiles, descriptor)
	out := make([]map[string]any, 0, len(fields))
	seenAccessors := map[string]string{}
	for _, field := range fields {
		if err := validateJavaIdentifier("field", string(field.Name())); err != nil {
			return nil, err
		}
		// Generated message bodies declare WEBPB_METHOD/CONTEXT/PATH/META
		// constants; a field with one of those names duplicates the field.
		switch string(field.Name()) {
		case "WEBPB_METHOD", "WEBPB_CONTEXT", "WEBPB_PATH", "WEBPB_META":
			return nil, fmt.Errorf("invalid Java field name %q in %s: collides with generated constant, rename the proto field", field.Name(), descriptor.FullName())
		}
		// Getter/setter names capitalize only the first letter, so fields
		// differing only in first-letter case ("x" and "X") would emit
		// duplicate getX/setX methods.
		accessor := core.Capitalize(string(field.Name()))
		if existing, ok := seenAccessors[accessor]; ok {
			return nil, fmt.Errorf("duplicate Java accessor name %q for fields %q and %q in %s", accessor, existing, field.Name(), descriptor.FullName())
		}
		seenAccessors[accessor] = string(field.Name())
		fieldType, err := g.getFieldType(field)
		if err != nil {
			return nil, err
		}
		owner, _ := field.Parent().(protoreflect.MessageDescriptor)
		if owner == nil {
			owner = descriptor
		}
		annos, err := g.getFieldAnnotations(owner, field, autoAliases[string(field.Name())])
		if err != nil {
			return nil, err
		}
		entry := map[string]any{
			"type":  fieldType,
			"name":  string(field.Name()),
			"annos": annos,
		}
		if literal, ok := g.defaultLiteral(field); ok {
			entry["default"] = literal
		}
		out = append(out, entry)
	}
	return out, nil
}

func (g *MessageGenerator) getFieldType(field protoreflect.FieldDescriptor) (string, error) {
	if field.IsMap() {
		key := core.GetMapKeyDescriptor(field)
		value := core.GetMapValueDescriptor(field)
		keyType, err := g.toType(key)
		if err != nil {
			return "", err
		}
		valueType, err := g.toType(value)
		if err != nil {
			return "", err
		}
		container, err := g.imports.ImportClassOrInterface("Map")
		if err != nil {
			return "", err
		}
		return container + "<" + keyType + ", " + valueType + ">", nil
	}
	if field.Cardinality() == protoreflect.Repeated {
		elemType, err := g.toType(field)
		if err != nil {
			return "", err
		}
		moveValid := shouldMoveValidToTypeArgument(field)
		if moveValid {
			if _, err := g.imports.ImportAnnotation("@Valid"); err != nil {
				return "", err
			}
		}
		javaOpts := core.GetFieldOpts(field, core.HasFieldJava).GetJava()
		container := "List"
		if javaOpts.GetAsSet() {
			container = "Set"
		} else if javaOpts.GetAsCollection() {
			container = "Collection"
		}
		containerName, err := g.imports.ImportClassOrInterface(container)
		if err != nil {
			return "", err
		}
		containerType := containerName + "<" + elemType + ">"
		if moveValid {
			containerType = strings.Replace(containerType, "<", "<@Valid ", 1)
		}
		return containerType, nil
	}
	return g.toType(field)
}

func shouldMoveValidToTypeArgument(field protoreflect.FieldDescriptor) bool {
	return field.Cardinality() == protoreflect.Repeated &&
		!field.IsMap() &&
		field.Kind() == protoreflect.MessageKind &&
		fieldAnnotationRequestsValid(field)
}

func fieldAnnotationRequestsValid(field protoreflect.FieldDescriptor) bool {
	for _, anno := range core.GetFieldOpts(field, core.HasFieldJava).GetJava().GetAnnotation() {
		if isValidAnnotationRequest(anno) {
			return true
		}
	}
	if core.GetFieldValidation(field).GetValid() {
		return true
	}
	return false
}

func isValidAnnotationRequest(anno string) bool {
	trimmed := strings.TrimSpace(anno)
	return trimmed == "@Valid" || strings.HasPrefix(trimmed, "@Valid(")
}

func (g *MessageGenerator) getFieldAnnotations(descriptor protoreflect.MessageDescriptor, field protoreflect.FieldDescriptor, alias string) ([]string, error) {
	filter := NewAnnotationDistinctFilter(g.imports, g.webpbOpts.GetRepeatableAnnotation())
	var annotations []string
	for _, src := range [][]string{
		core.GetFieldOpts(field, core.HasFieldJava).GetJava().GetAnnotation(),
		core.GetMessageOpts(descriptor, core.HasMessageJava).GetJava().GetFieldAnnotation(),
		g.fileOpts.GetFieldAnnotation(),
		g.webpbOpts.GetFieldAnnotation(),
	} {
		for _, anno := range src {
			anno = strings.ReplaceAll(anno, "{{_ALIAS_}}", alias)
			anno = strings.ReplaceAll(anno, "{{_FIELD_NAME_}}", string(field.Name()))
			annotations = append(annotations, anno)
		}
	}
	if valid := core.GetFieldValidation(field); valid != nil {
		if err := core.ValidateFieldValidation(field, valid); err != nil {
			return nil, err
		}
		mapping := core.ResolveJavaValidationMapping(g.fileDescriptor)
		if err := core.ValidateJavaValidationMapping(mapping); err != nil {
			return nil, err
		}
		annotations = append(annotations, core.RenderJavaFieldValidation(field, valid, mapping)...)
	}
	if core.GetFieldOpts(field, core.HasFieldOpt).GetOpt().GetInQuery() {
		annotations = append(annotations, "@"+core.RuntimePackage+".common.InQuery")
	}
	var out []string
	for _, anno := range annotations {
		if shouldMoveValidToTypeArgument(field) && isValidAnnotationRequest(anno) {
			continue
		}
		imported, err := g.imports.ImportAnnotation(anno)
		if err != nil {
			return nil, err
		}
		allow, err := filter.Allow(imported)
		if err != nil {
			return nil, err
		}
		if allow {
			out = append(out, imported)
		}
	}
	return out, nil
}

// defaultLiteral renders an explicit proto default as a Java initializer,
// matching the TS and Go generators instead of dropping the default.
func (g *MessageGenerator) defaultLiteral(field protoreflect.FieldDescriptor) (string, bool) {
	if field.IsList() || field.IsMap() || !field.HasDefault() {
		return "", false
	}
	value := field.Default()
	switch field.Kind() {
	case protoreflect.StringKind:
		return `"` + core.EscapeJavaStringContent(value.String()) + `"`, true
	case protoreflect.BoolKind:
		return strconv.FormatBool(value.Bool()), true
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return strconv.FormatInt(value.Int(), 10), true
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		// value.Int() panics on unsigned kinds, and a bare literal above
		// Integer.MAX_VALUE does not compile as an int; parse unsigned.
		u := value.Uint()
		if u > math.MaxInt32 {
			return `Integer.parseUnsignedInt("` + strconv.FormatUint(u, 10) + `")`, true
		}
		return strconv.FormatUint(u, 10), true
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return strconv.FormatInt(value.Int(), 10) + "L", true
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		u := value.Uint()
		if u > math.MaxInt64 {
			return `Long.parseUnsignedLong("` + strconv.FormatUint(u, 10) + `")`, true
		}
		return strconv.FormatUint(u, 10) + "L", true
	case protoreflect.FloatKind:
		f := value.Float()
		if math.IsInf(f, 1) {
			return "Float.POSITIVE_INFINITY", true
		}
		if math.IsInf(f, -1) {
			return "Float.NEGATIVE_INFINITY", true
		}
		if math.IsNaN(f) {
			return "Float.NaN", true
		}
		return strconv.FormatFloat(f, 'g', -1, 32) + "f", true
	case protoreflect.DoubleKind:
		f := value.Float()
		if math.IsInf(f, 1) {
			return "Double.POSITIVE_INFINITY", true
		}
		if math.IsInf(f, -1) {
			return "Double.NEGATIVE_INFINITY", true
		}
		if math.IsNaN(f) {
			return "Double.NaN", true
		}
		s := strconv.FormatFloat(f, 'g', -1, 64)
		// Boxed Double cannot take an int literal (Double d = 2 is a
		// compile error), and -0 would also lose the sign of -0.0.
		if !strings.ContainsAny(s, ".eE") {
			s += ".0"
		}
		return s, true
	case protoreflect.BytesKind:
		return `java.util.Base64.getDecoder().decode("` + base64.StdEncoding.EncodeToString(value.Bytes()) + `")`, true
	case protoreflect.EnumKind:
		if isWellKnownDescriptor(field.Enum()) {
			return strconv.Itoa(int(core.EnumDefaultNumber(field, field.Enum()))), true
		}
		// Cross-file enum types are placeholders with empty value sets;
		// resolve the real enum so the default is not silently dropped.
		enumDesc := field.Enum()
		if resolved := core.ResolveEnum(g.allFiles, string(enumDesc.FullName())); resolved != nil {
			enumDesc = resolved
		}
		enumValue := enumDesc.Values().ByNumber(core.EnumDefaultNumber(field, enumDesc))
		if enumValue == nil {
			return "", false
		}
		ref, err := g.imports.ImportGenericDescriptor(enumDesc)
		if err != nil {
			return "", false
		}
		return ref + "." + string(enumValue.Name()), true
	default:
		return "", false
	}
}

func (g *MessageGenerator) toType(field protoreflect.FieldDescriptor) (string, error) {
	if typ, ok := javaPrimitiveTypes[field.Kind()]; ok {
		return typ, nil
	}
	// Well-known google.protobuf types have no webpb-generated Java
	// class and the runtime carries no protobuf-java dependency, so
	// importing com.google.protobuf.* would not compile for users
	// following the README setup. Render them opaque, like TS.
	// google.protobuf.Any is the exception: the import mapper already
	// rewrites it to the runtime's marker interface.
	if isWellKnownDescriptor(core.GetGenericDescriptor(field)) &&
		string(core.GetGenericDescriptor(field).FullName()) != "google.protobuf.Any" {
		return "Object", nil
	}
	return g.imports.ImportGenericDescriptor(core.GetGenericDescriptor(field))
}

func isWellKnownDescriptor(d protoreflect.Descriptor) bool {
	return d != nil && strings.HasPrefix(string(d.FullName()), "google.protobuf.")
}

func javaGenGetterOrDefault(opts *webpb.JavaFileOpts) bool {
	if opts == nil {
		return true
	}
	return opts.GetGenGetter()
}

func javaGenSetterOrDefault(opts *webpb.JavaFileOpts) bool {
	if opts == nil {
		return true
	}
	return opts.GetGenSetter()
}

func (g *MessageGenerator) getNestedMessages(descriptor protoreflect.MessageDescriptor, level int) ([]string, error) {
	engine, err := sharedJavaEngine()
	if err != nil {
		return nil, err
	}
	var nested []string
	for i := 0; i < descriptor.Messages().Len(); i++ {
		msg := descriptor.Messages().Get(i)
		// Skip map entries by descriptor flag, not guessed name (see tsgen).
		if msg.IsMapEntry() || core.IsAugmentMessage(msg) {
			continue
		}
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
		enumGen, err := NewEnumGenerator(descriptor.ParentFile())
		if err != nil {
			return nil, err
		}
		// Share the message imports so Enumeration<...> lands in this file.
		enumGen.imports = g.imports
		content, err := enumGen.Generate(enumDescriptor, "nested.enum")
		if err != nil {
			return nil, err
		}
		indent := strings.Repeat(" ", level*2)
		re := regexp.MustCompile(`(?m)^(.+)$`)
		content = re.ReplaceAllString(content, indent+"$1")
		nested = append(nested, content)
	}
	return nested, nil
}
