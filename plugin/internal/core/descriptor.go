package core

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/jinganix/webpb/plugin/internal/commons"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// IsEnum reports whether a field has enum type.
func IsEnum(field protoreflect.FieldDescriptor) bool {
	return field.Kind() == protoreflect.EnumKind
}

// IsMessage reports whether a field has message type.
func IsMessage(field protoreflect.FieldDescriptor) bool {
	return field.Kind() == protoreflect.MessageKind || field.Kind() == protoreflect.GroupKind
}

// GetGenericDescriptor returns the enum or message descriptor for a field.
func GetGenericDescriptor(field protoreflect.FieldDescriptor) protoreflect.Descriptor {
	if IsEnum(field) {
		return field.Enum()
	}
	return field.Message()
}

// EnumDefaultNumber returns the numeric value of an enum field's
// explicit default. Cross-file enum fields carry placeholder enum
// descriptors whose Default() collapses to 0, so prefer parsing the
// default_value name from the field's descriptor proto against the
// resolved enum; fall back to Default().Enum() when unresolvable.
func EnumDefaultNumber(field protoreflect.FieldDescriptor, enumDesc protoreflect.EnumDescriptor) protoreflect.EnumNumber {
	if enumDesc != nil {
		if pb := protodesc.ToFieldDescriptorProto(field); pb != nil {
			if name := pb.GetDefaultValue(); name != "" {
				if ev := enumDesc.Values().ByName(protoreflect.Name(name)); ev != nil {
					return ev.Number()
				}
			}
		}
	}
	return field.Default().Enum()
}

// ResolveNestedTypes returns descriptor and all nested message types.
func ResolveNestedTypes(descriptor protoreflect.Descriptor) []protoreflect.Descriptor {
	result := []protoreflect.Descriptor{descriptor}
	if msg, ok := descriptor.(protoreflect.MessageDescriptor); ok {
		nested := msg.Messages()
		for i := 0; i < nested.Len(); i++ {
			result = append(result, ResolveNestedTypes(nested.Get(i))...)
		}
	}
	return result
}

// ResolveTopLevelTypes returns top-level messages and enums recursively including dependencies.
func ResolveTopLevelTypes(fd protoreflect.FileDescriptor) []protoreflect.Descriptor {
	return resolveTopLevelTypesVisited(fd, map[string]struct{}{})
}

func resolveTopLevelTypesVisited(fd protoreflect.FileDescriptor, visited map[string]struct{}) []protoreflect.Descriptor {
	if fd == nil {
		return nil
	}
	if _, ok := visited[fd.Path()]; ok {
		return nil
	}
	visited[fd.Path()] = struct{}{}
	var result []protoreflect.Descriptor
	msgs := fd.Messages()
	for i := 0; i < msgs.Len(); i++ {
		result = append(result, msgs.Get(i))
	}
	enums := fd.Enums()
	for i := 0; i < enums.Len(); i++ {
		result = append(result, enums.Get(i))
	}
	deps := fd.Imports()
	for i := 0; i < deps.Len(); i++ {
		result = append(result, resolveTopLevelTypesVisited(deps.Get(i).FileDescriptor, visited)...)
	}
	return result
}

func endsWithName(fullName, name string) bool {
	p1 := strings.Split(fullName, ".")
	p2 := strings.Split(name, ".")
	if len(p1) < len(p2) {
		return false
	}
	for i := 1; i <= len(p2); i++ {
		if p1[len(p1)-i] != p2[len(p2)-i] {
			return false
		}
	}
	return true
}

// ResolveMessagePreferFile resolves a free-form message name preferring
// the from-descriptor's own file (proto scoping: an unqualified name
// means the same-package type), falling back to the whole file set.
// Resolving across all files first picks an unrelated same-named type
// from another package when both exist.
func ResolveMessagePreferFile(files []protoreflect.FileDescriptor, from protoreflect.Descriptor, name string) protoreflect.MessageDescriptor {
	if from != nil && from.ParentFile() != nil {
		if found := ResolveMessage([]protoreflect.FileDescriptor{from.ParentFile()}, name); found != nil {
			return found
		}
	}
	return ResolveMessage(files, name)
}

// ResolveMessage finds a message descriptor by suffix name.
func ResolveMessage(descriptors []protoreflect.FileDescriptor, name string) protoreflect.MessageDescriptor {
	return resolveMessageVisited(descriptors, name, map[string]struct{}{})
}

func resolveMessageVisited(descriptors []protoreflect.FileDescriptor, name string, visited map[string]struct{}) protoreflect.MessageDescriptor {
	for _, fd := range descriptors {
		if fd == nil {
			continue
		}
		if _, ok := visited[fd.Path()]; ok {
			continue
		}
		visited[fd.Path()] = struct{}{}
		msgs := fd.Messages()
		for i := 0; i < msgs.Len(); i++ {
			if endsWithName(string(msgs.Get(i).FullName()), name) {
				return msgs.Get(i)
			}
		}
		// Nested messages (e.g. extends: "Outer.Inner") only match after
		// the top-level pass, so existing top-level matches keep winning.
		for i := 0; i < msgs.Len(); i++ {
			for _, nested := range ResolveNestedTypes(msgs.Get(i))[1:] {
				if endsWithName(string(nested.FullName()), name) {
					return nested.(protoreflect.MessageDescriptor)
				}
			}
		}
		deps := make([]protoreflect.FileDescriptor, fd.Imports().Len())
		for i := 0; i < fd.Imports().Len(); i++ {
			deps[i] = fd.Imports().Get(i).FileDescriptor
		}
		if found := resolveMessageVisited(deps, name, visited); found != nil {
			return found
		}
	}
	return nil
}

// ResolveEnum finds an enum descriptor by suffix name.
func ResolveEnum(descriptors []protoreflect.FileDescriptor, name string) protoreflect.EnumDescriptor {
	return resolveEnumVisited(descriptors, name, map[string]struct{}{})
}

func resolveEnumVisited(descriptors []protoreflect.FileDescriptor, name string, visited map[string]struct{}) protoreflect.EnumDescriptor {
	for _, fd := range descriptors {
		if fd == nil {
			continue
		}
		if _, ok := visited[fd.Path()]; ok {
			continue
		}
		visited[fd.Path()] = struct{}{}
		// collectFileEnums lists top-level enums first, then nested ones.
		for _, enum := range collectFileEnums(fd) {
			if endsWithName(string(enum.FullName()), name) {
				return enum
			}
		}
		deps := make([]protoreflect.FileDescriptor, fd.Imports().Len())
		for i := 0; i < fd.Imports().Len(); i++ {
			deps[i] = fd.Imports().Get(i).FileDescriptor
		}
		if found := resolveEnumVisited(deps, name, visited); found != nil {
			return found
		}
	}
	return nil
}

// ResolveEnumValue finds an enum value descriptor by suffix name.
func ResolveEnumValue(descriptors []protoreflect.FileDescriptor, name string) protoreflect.EnumValueDescriptor {
	return resolveEnumValueVisited(descriptors, name, map[string]struct{}{})
}

func resolveEnumValueVisited(descriptors []protoreflect.FileDescriptor, name string, visited map[string]struct{}) protoreflect.EnumValueDescriptor {
	for _, fd := range descriptors {
		if fd == nil {
			continue
		}
		if _, ok := visited[fd.Path()]; ok {
			continue
		}
		visited[fd.Path()] = struct{}{}
		for _, enum := range collectFileEnums(fd) {
			values := enum.Values()
			for j := 0; j < values.Len(); j++ {
				value := values.Get(j)
				if endsWithName(string(value.FullName()), name) {
					return value
				}
			}
		}
		if enumName, valueName, ok := splitEnumValueName(name); ok {
			for _, enum := range collectFileEnums(fd) {
				if string(enum.Name()) != enumName {
					continue
				}
				if value := enum.Values().ByName(protoreflect.Name(valueName)); value != nil {
					return value
				}
			}
		}
		deps := make([]protoreflect.FileDescriptor, fd.Imports().Len())
		for i := 0; i < fd.Imports().Len(); i++ {
			deps[i] = fd.Imports().Get(i).FileDescriptor
		}
		if found := resolveEnumValueVisited(deps, name, visited); found != nil {
			return found
		}
	}
	return nil
}

func splitEnumValueName(name string) (enumName, valueName string, ok bool) {
	parts := strings.Split(name, ".")
	if len(parts) < 2 {
		return "", "", false
	}
	return parts[len(parts)-2], parts[len(parts)-1], true
}

func collectFileEnums(fd protoreflect.FileDescriptor) []protoreflect.EnumDescriptor {
	var enums []protoreflect.EnumDescriptor
	for i := 0; i < fd.Enums().Len(); i++ {
		enums = append(enums, fd.Enums().Get(i))
	}
	var collectFromMessage func(protoreflect.MessageDescriptor)
	collectFromMessage = func(msg protoreflect.MessageDescriptor) {
		for i := 0; i < msg.Enums().Len(); i++ {
			enums = append(enums, msg.Enums().Get(i))
		}
		for i := 0; i < msg.Messages().Len(); i++ {
			collectFromMessage(msg.Messages().Get(i))
		}
	}
	for i := 0; i < fd.Messages().Len(); i++ {
		collectFromMessage(fd.Messages().Get(i))
	}
	return enums
}

// ResolveDescriptorFile finds the file that owns a descriptor when ParentFile is unavailable.
func ResolveDescriptorFile(root protoreflect.FileDescriptor, descriptor protoreflect.Descriptor) protoreflect.FileDescriptor {
	if fd := descriptor.ParentFile(); fd != nil {
		return fd
	}
	if root == nil {
		return nil
	}
	target := string(descriptor.FullName())
	var search func(protoreflect.FileDescriptor) protoreflect.FileDescriptor
	visited := map[string]struct{}{}
	search = func(fd protoreflect.FileDescriptor) protoreflect.FileDescriptor {
		if fd == nil {
			return nil
		}
		if _, ok := visited[fd.Path()]; ok {
			return nil
		}
		visited[fd.Path()] = struct{}{}
		for i := 0; i < fd.Messages().Len(); i++ {
			for _, d := range ResolveNestedTypes(fd.Messages().Get(i)) {
				if string(d.FullName()) == target {
					return fd
				}
			}
		}
		// Nested enums (Outer.Kind) are not top-level file enums; a
		// placeholder nested-enum descriptor otherwise resolves to no
		// declaring file and its importer falls back to the bare name.
		for _, enum := range collectFileEnums(fd) {
			if string(enum.FullName()) == target {
				return fd
			}
		}
		for i := 0; i < fd.Imports().Len(); i++ {
			if found := search(fd.Imports().Get(i).FileDescriptor); found != nil {
				return found
			}
		}
		return nil
	}
	return search(root)
}

// ResolveDeclaringFile returns the file that declares descriptor, searching the given file set
// without following imports. Placeholder descriptors (e.g. a field type referenced by an augment
// message) have no parent file, and they may be declared outside the augmented file's import
// closure, so the caller must search every input file instead of one root file.
func ResolveDeclaringFile(files []protoreflect.FileDescriptor, descriptor protoreflect.Descriptor) protoreflect.FileDescriptor {
	if descriptor == nil {
		return nil
	}
	if fd := descriptor.ParentFile(); fd != nil {
		return fd
	}
	target := string(descriptor.FullName())
	for _, fd := range files {
		if fd == nil {
			continue
		}
		for i := 0; i < fd.Messages().Len(); i++ {
			for _, d := range ResolveNestedTypes(fd.Messages().Get(i)) {
				if string(d.FullName()) == target {
					return fd
				}
			}
		}
		for _, enum := range collectFileEnums(fd) {
			if string(enum.FullName()) == target {
				return fd
			}
		}
	}
	return nil
}

// ResolveFile finds a file descriptor by regex name match.
func ResolveFile(descriptors []protoreflect.FileDescriptor, regex string) protoreflect.FileDescriptor {
	pattern := regexp.MustCompile(regex)
	return resolveFileVisited(descriptors, pattern, map[string]struct{}{})
}

func resolveFileVisited(descriptors []protoreflect.FileDescriptor, pattern *regexp.Regexp, visited map[string]struct{}) protoreflect.FileDescriptor {
	for _, fd := range descriptors {
		if fd == nil {
			continue
		}
		if _, ok := visited[fd.Path()]; ok {
			continue
		}
		visited[fd.Path()] = struct{}{}
		if pattern.MatchString(fd.Path()) {
			return fd
		}
		deps := make([]protoreflect.FileDescriptor, fd.Imports().Len())
		for i := 0; i < fd.Imports().Len(); i++ {
			deps[i] = fd.Imports().Get(i).FileDescriptor
		}
		if found := resolveFileVisited(deps, pattern, visited); found != nil {
			return found
		}
	}
	return nil
}

// GetFieldTypePackage returns the package of a field's message or enum type.
func GetFieldTypePackage(field protoreflect.FieldDescriptor) string {
	if IsMessage(field) {
		if fd := field.Message().ParentFile(); fd != nil {
			return string(fd.Package())
		}
		return ""
	}
	if IsEnum(field) {
		if fd := field.Enum().ParentFile(); fd != nil {
			return string(fd.Package())
		}
		return ""
	}
	return ""
}

// GetFieldTypeSimpleName returns the simple type name of a field.
func GetFieldTypeSimpleName(field protoreflect.FieldDescriptor) string {
	if IsMessage(field) {
		return string(field.Message().Name())
	}
	if IsEnum(field) {
		return string(field.Enum().Name())
	}
	return field.Kind().String()
}

// GetFieldTypeFullName returns the full type name of a field.
func GetFieldTypeFullName(field protoreflect.FieldDescriptor) string {
	if IsMessage(field) {
		return string(field.Message().FullName())
	}
	if IsEnum(field) {
		return string(field.Enum().FullName())
	}
	return field.Kind().String()
}

// GetMapKeyDescriptor returns the key field of a map entry message.
func GetMapKeyDescriptor(field protoreflect.FieldDescriptor) protoreflect.FieldDescriptor {
	return field.Message().Fields().Get(0)
}

// GetMapValueDescriptor returns the value field of a map entry message.
func GetMapValueDescriptor(field protoreflect.FieldDescriptor) protoreflect.FieldDescriptor {
	return field.Message().Fields().Get(1)
}

// Validation validates path variable accessors against a message descriptor.
func Validation(group commons.SegmentGroup, descriptor protoreflect.MessageDescriptor, files []protoreflect.FileDescriptor) error {
	for _, segment := range group.PathSegments() {
		if segment.IsAccessor() && !validateAccessor(segment.Value(), descriptor, files, false) {
			return fmt.Errorf("invalid accessor %s", segment.Value())
		}
	}
	for _, segment := range group.QuerySegments() {
		if segment.IsAccessor() && !validateAccessor(segment.Value(), descriptor, files, true) {
			return fmt.Errorf("invalid accessor %s", segment.Value())
		}
	}
	return nil
}

// validateAccessor checks one dotted accessor. allowMapFinal controls whether a
// map may be the final segment: query parameters have a cross-runtime
// expansion convention (repeated key=k,v), while path segments have no agreed
// rendering (TS "[object Object]", Go "map[...]", Java coercion error).
func validateAccessor(accessor string, descriptor protoreflect.MessageDescriptor, files []protoreflect.FileDescriptor, allowMapFinal bool) bool {
	names := strings.Split(accessor, ".")
	for i, name := range names {
		field := findMemberField(files, descriptor, name)
		if field == nil {
			return false
		}
		if i == len(names)-1 {
			// Map finals are only valid in query parameters. Message/group/bytes
			// finals have no agreed rendering (TS "[object Object]", Go struct
			// dump, Java coercion throw). A map field reflects as a message kind,
			// so it must be handled before the switch.
			if field.IsMap() {
				return allowMapFinal
			}
			switch field.Kind() {
			case protoreflect.MessageKind, protoreflect.GroupKind, protoreflect.BytesKind:
				return false
			}
			return true
		}
		// Traversing a repeated/map field has no single nested message to
		// read the next segment from (map entry pseudo-fields key/value
		// otherwise pass accidentally), so generators would silently
		// render an empty segment; reject at codegen like other bad paths.
		if field.IsList() || field.IsMap() || !IsMessage(field) {
			return false
		}
		descriptor = field.Message()
		if resolved := FindMessageDescriptor(files, descriptor.FullName()); resolved != nil {
			descriptor = resolved
		}
	}
	return true
}

// findMemberField looks up a field by proto name among the message's own,
// extended and augment-contributed fields, so path placeholders may
// reference fields contributed via extends/augment_of. The extends chain
// is resolved across all files (not just the same file) because a child
// message may extend a parent declared in an imported proto.
func findMemberField(files []protoreflect.FileDescriptor, descriptor protoreflect.MessageDescriptor, name string) protoreflect.FieldDescriptor {
	visited := map[string]struct{}{}
	current := descriptor
	for current != nil {
		fullName := string(current.FullName())
		if _, ok := visited[fullName]; ok {
			break
		}
		visited[fullName] = struct{}{}
		for _, field := range GetMemberFields(files, current) {
			if string(field.Name()) == name {
				return field
			}
		}
		// No fallback to raw Fields(): that would accept omitted fields,
		// which are not generated (Go struct / Java class), leaving the
		// path renderer referencing a member that does not exist.
		extends := GetMessageOpts(current, HasMessageOpt).GetOpt().GetExtends()
		if extends == "" {
			break
		}
		current = ResolveMessagePreferFile(files, current, extends)
	}
	return nil
}

// FindMessageDescriptor locates a message descriptor by full name across files.
func FindMessageDescriptor(files []protoreflect.FileDescriptor, name protoreflect.FullName) protoreflect.MessageDescriptor {
	var search func(protoreflect.MessageDescriptor) protoreflect.MessageDescriptor
	search = func(descriptor protoreflect.MessageDescriptor) protoreflect.MessageDescriptor {
		if descriptor.FullName() == name {
			return descriptor
		}
		for i := 0; i < descriptor.Messages().Len(); i++ {
			if found := search(descriptor.Messages().Get(i)); found != nil {
				return found
			}
		}
		return nil
	}
	for _, fd := range files {
		for i := 0; i < fd.Messages().Len(); i++ {
			if found := search(fd.Messages().Get(i)); found != nil {
				return found
			}
		}
	}
	return nil
}
