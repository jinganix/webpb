package core

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
)

func parseOptsFromUnknown[T proto.Message](opts proto.Message, newMsg func() T, pred func(T) bool) T {
	def := newMsg()
	if opts == nil {
		return def
	}
	unknown := opts.ProtoReflect().GetUnknown()
	for len(unknown) > 0 {
		num, typ, n := protowire.ConsumeTag(unknown)
		if n < 0 {
			break
		}
		unknown = unknown[n:]
		if typ == protowire.BytesType {
			val, m := protowire.ConsumeBytes(unknown)
			if m < 0 {
				break
			}
			unknown = unknown[m:]
			msg := newMsg()
			if err := proto.Unmarshal(val, msg); err != nil {
				continue
			}
			if pred(msg) {
				return msg
			}
			continue
		}
		m := protowire.ConsumeFieldValue(num, typ, unknown)
		if m < 0 {
			break
		}
		unknown = unknown[m:]
	}
	return def
}

func getExtension[T proto.Message](opts proto.Message, ext protoreflect.ExtensionType, pred func(T) bool) (T, bool) {
	var zero T
	if opts == nil {
		return zero, false
	}
	if v, ok := proto.GetExtension(opts, ext).(T); ok && pred(v) {
		return v, true
	}
	return zero, false
}

func resolveFileOpts(opts proto.Message, pred func(*webpb.FileOpts) bool) *webpb.FileOpts {
	if msg := parseOptsFromUnknown(opts, func() *webpb.FileOpts { return &webpb.FileOpts{} }, pred); pred(msg) {
		return msg
	}
	if v, ok := getExtension[*webpb.FileOpts](opts, webpb.E_FOpts, pred); ok {
		return v
	}
	return &webpb.FileOpts{}
}

func resolveMessageOpts(opts proto.Message, pred func(*webpb.MessageOpts) bool) *webpb.MessageOpts {
	if msg := parseOptsFromUnknown(opts, func() *webpb.MessageOpts { return &webpb.MessageOpts{} }, pred); pred(msg) {
		return msg
	}
	if v, ok := getExtension[*webpb.MessageOpts](opts, webpb.E_MOpts, pred); ok {
		return v
	}
	return &webpb.MessageOpts{}
}

func resolveEnumOpts(opts proto.Message, pred func(*webpb.EnumOpts) bool) *webpb.EnumOpts {
	if msg := parseOptsFromUnknown(opts, func() *webpb.EnumOpts { return &webpb.EnumOpts{} }, pred); pred(msg) {
		return msg
	}
	if v, ok := getExtension[*webpb.EnumOpts](opts, webpb.E_EOpts, pred); ok {
		return v
	}
	return &webpb.EnumOpts{}
}

func resolveFieldOpts(opts proto.Message, pred func(*webpb.FieldOpts) bool) *webpb.FieldOpts {
	if msg := parseOptsFromUnknown(opts, func() *webpb.FieldOpts { return &webpb.FieldOpts{} }, pred); pred(msg) {
		return msg
	}
	if v, ok := getExtension[*webpb.FieldOpts](opts, webpb.E_Opts, pred); ok {
		return v
	}
	return &webpb.FieldOpts{}
}

func resolveEnumValueOpts(opts proto.Message, pred func(*webpb.EnumValueOpts) bool) *webpb.EnumValueOpts {
	if msg := parseOptsFromUnknown(opts, func() *webpb.EnumValueOpts { return &webpb.EnumValueOpts{} }, pred); pred(msg) {
		return msg
	}
	if v, ok := getExtension[*webpb.EnumValueOpts](opts, webpb.E_VOpts, pred); ok {
		return v
	}
	return &webpb.EnumValueOpts{}
}

func hasFileJava(opts *webpb.FileOpts) bool          { return opts.GetJava() != nil }
func hasFileTs(opts *webpb.FileOpts) bool            { return opts.GetTs() != nil }
func hasFileGo(opts *webpb.FileOpts) bool            { return opts.GetGo() != nil }
func hasMessageGo(opts *webpb.MessageOpts) bool      { return opts.GetGo() != nil }
func hasEnumGo(opts *webpb.EnumOpts) bool            { return opts.GetGo() != nil }
func hasFieldGo(opts *webpb.FieldOpts) bool          { return opts.GetGo() != nil }
func hasEnumValueGo(opts *webpb.EnumValueOpts) bool  { return opts.GetGo() != nil }
func hasMessageOpt(opts *webpb.MessageOpts) bool     { return opts.GetOpt() != nil }
func hasMessageJava(opts *webpb.MessageOpts) bool    { return opts.GetJava() != nil }
func hasMessageTs(opts *webpb.MessageOpts) bool      { return opts.GetTs() != nil }
func hasEnumOpt(opts *webpb.EnumOpts) bool           { return opts.GetOpt() != nil }
func hasEnumJava(opts *webpb.EnumOpts) bool          { return opts.GetJava() != nil }
func hasEnumTs(opts *webpb.EnumOpts) bool            { return opts.GetTs() != nil }
func hasFieldOpt(opts *webpb.FieldOpts) bool         { return opts.GetOpt() != nil }
func hasFieldJava(opts *webpb.FieldOpts) bool        { return opts.GetJava() != nil }
func hasFieldTs(opts *webpb.FieldOpts) bool          { return opts.GetTs() != nil }
func hasEnumValueOpt(opts *webpb.EnumValueOpts) bool { return opts.GetOpt() != nil }

// GetWebpbFileOpts resolves webpb options from the webpb options proto dependency.
func GetWebpbFileOpts(fd protoreflect.FileDescriptor, pred func(*webpb.FileOpts) bool) *webpb.FileOpts {
	deps := fileDependencies(fd)
	wd := ResolveFile(deps, WebpbOptions)
	return GetFileOpts(wd, pred)
}

// GetFileOpts resolves FileOpts from descriptor options.
func GetFileOpts(fd protoreflect.FileDescriptor, pred func(*webpb.FileOpts) bool) *webpb.FileOpts {
	if fd == nil {
		return &webpb.FileOpts{}
	}
	opts, _ := fd.Options().(proto.Message)
	return resolveFileOpts(opts, pred)
}

// GetMessageOpts resolves MessageOpts from descriptor options.
func GetMessageOpts(msg protoreflect.MessageDescriptor, pred func(*webpb.MessageOpts) bool) *webpb.MessageOpts {
	if msg == nil {
		return &webpb.MessageOpts{}
	}
	opts, _ := msg.Options().(proto.Message)
	return resolveMessageOpts(opts, pred)
}

// GetEnumOpts resolves EnumOpts from descriptor options.
func GetEnumOpts(enum protoreflect.EnumDescriptor, pred func(*webpb.EnumOpts) bool) *webpb.EnumOpts {
	if enum == nil {
		return &webpb.EnumOpts{}
	}
	opts, _ := enum.Options().(proto.Message)
	return resolveEnumOpts(opts, pred)
}

// GetFieldOpts resolves FieldOpts from descriptor options.
func GetFieldOpts(field protoreflect.FieldDescriptor, pred func(*webpb.FieldOpts) bool) *webpb.FieldOpts {
	if field == nil {
		return &webpb.FieldOpts{}
	}
	opts, _ := field.Options().(proto.Message)
	return resolveFieldOpts(opts, pred)
}

// GetEnumValueOpts resolves EnumValueOpts from descriptor options.
func GetEnumValueOpts(value protoreflect.EnumValueDescriptor, pred func(*webpb.EnumValueOpts) bool) *webpb.EnumValueOpts {
	if value == nil {
		return &webpb.EnumValueOpts{}
	}
	opts, _ := value.Options().(proto.Message)
	return resolveEnumValueOpts(opts, pred)
}

// EnumValueString returns the explicit (v_opts).opt.value wire string of
// an enum value and whether one was declared at all. Presence matters:
// an explicit empty string is a deliberate wire value ("") and must not
// be conflated with an unset value, which generators fall back to the
// member name for. The generated options type carries *string, so a
// declared "" is distinguishable from an absent field.
func EnumValueString(value protoreflect.EnumValueDescriptor) (string, bool) {
	opt := GetEnumValueOpts(value, hasEnumValueOpt).GetOpt()
	if opt == nil || opt.Value == nil {
		return "", false
	}
	return *opt.Value, true
}

// IsStringValue reports whether an enum uses string values.
func IsStringValue(enum protoreflect.EnumDescriptor) bool {
	enumOpts := GetEnumOpts(enum, hasEnumOpt)
	if enumOpts.GetOpt().GetStringValue() {
		return true
	}
	values := enum.Values()
	for i := 0; i < values.Len(); i++ {
		if _, ok := EnumValueString(values.Get(i)); ok {
			return true
		}
	}
	return false
}

// GetExtendedMessages returns the extend chain for a message, resolving
// extends targets through the message file's import closure.
func GetExtendedMessages(msg protoreflect.MessageDescriptor) []protoreflect.MessageDescriptor {
	return getExtendedMessages(nil, msg)
}

// GetExtendedMessagesIn returns the extend chain for a message, resolving
// extends targets across every file in the request. extends is a free-form
// string protoc does not validate, so the target may live in a file the
// extending file does not import.
func GetExtendedMessagesIn(all []protoreflect.FileDescriptor, msg protoreflect.MessageDescriptor) []protoreflect.MessageDescriptor {
	return getExtendedMessages(all, msg)
}

func getExtendedMessages(all []protoreflect.FileDescriptor, msg protoreflect.MessageDescriptor) []protoreflect.MessageDescriptor {
	// Prefer the extending file's import closure (historical resolution
	// order); fall back to every file in the request for targets in
	// files the extending file does not import.
	resolve := func(current protoreflect.MessageDescriptor, extends string) protoreflect.MessageDescriptor {
		if current != nil && current.ParentFile() != nil {
			if found := ResolveMessage([]protoreflect.FileDescriptor{current.ParentFile()}, extends); found != nil {
				return found
			}
		}
		return ResolveMessage(all, extends)
	}
	var descriptors []protoreflect.MessageDescriptor
	reverse := func() []protoreflect.MessageDescriptor {
		for i, j := 0, len(descriptors)-1; i < j; i, j = i+1, j-1 {
			descriptors[i], descriptors[j] = descriptors[j], descriptors[i]
		}
		return descriptors
	}
	visited := map[string]struct{}{string(msg.FullName()): {}}
	current := msg
	for {
		messageOpts := GetMessageOpts(current, hasMessageOpt).GetOpt()
		if messageOpts.GetExtends() == "" {
			return reverse()
		}
		current = resolve(current, messageOpts.GetExtends())
		if current != nil {
			// Guard extends cycles (A extends B, B extends A): extends is a
			// free-form string protoc does not validate, and an unguarded
			// walk hangs the generator forever.
			if _, ok := visited[string(current.FullName())]; ok {
				return reverse()
			}
			visited[string(current.FullName())] = struct{}{}
			descriptors = append(descriptors, current)
		}
	}
}

// CheckExtendsCycle returns an error when the extends chain of msg loops
// back to a message already on the chain (including msg itself). extends
// is a free-form string protoc does not validate; field collection guards
// the walk, but TS/Java would still emit `class A extends B` +
// `class B extends A`, which cannot compile or load.
func CheckExtendsCycle(all []protoreflect.FileDescriptor, msg protoreflect.MessageDescriptor) error {
	resolve := func(current protoreflect.MessageDescriptor, extends string) protoreflect.MessageDescriptor {
		if current != nil && current.ParentFile() != nil {
			if found := ResolveMessage([]protoreflect.FileDescriptor{current.ParentFile()}, extends); found != nil {
				return found
			}
		}
		return ResolveMessage(all, extends)
	}
	visited := map[string]struct{}{string(msg.FullName()): {}}
	current := msg
	for {
		extends := GetMessageOpts(current, hasMessageOpt).GetOpt().GetExtends()
		if extends == "" {
			return nil
		}
		current = resolve(current, extends)
		if current == nil {
			return nil
		}
		if _, ok := visited[string(current.FullName())]; ok {
			return fmt.Errorf("cyclic extends involving `%s` (chain reaches `%s` again), remove the extends cycle", msg.FullName(), current.FullName())
		}
		visited[string(current.FullName())] = struct{}{}
	}
}

// CheckDuplicatedFields returns an error when extended/augment fields have duplicate names,
// or when the generated message itself (own + augment fields) reuses a field number.
func CheckDuplicatedFields(all []protoreflect.FileDescriptor, msg protoreflect.MessageDescriptor) error {
	if err := CheckExtendsCycle(all, msg); err != nil {
		return err
	}
	fields := GetAllFields(all, msg)
	seenNames := make(map[string]protoreflect.FieldDescriptor)
	for _, field := range fields {
		name := string(field.Name())
		if existing, ok := seenNames[name]; ok {
			return fmt.Errorf(
				"Duplicated field name `%s.%s` (also in `%s`) in %s when extends/augment",
				msg.Name(),
				name,
				existing.Parent().(protoreflect.MessageDescriptor).FullName(),
				field.Parent().(protoreflect.MessageDescriptor).ParentFile().Path(),
			)
		}
		seenNames[name] = field
	}

	seenNumbers := make(map[protoreflect.FieldNumber]protoreflect.FieldDescriptor)
	for _, field := range GetMemberFields(all, msg) {
		if existing, ok := seenNumbers[field.Number()]; ok {
			return fmt.Errorf(
				"Duplicated field number `%s.%s`=%d (also `%s.%s`) when augment",
				msg.Name(),
				field.Name(),
				field.Number(),
				existing.Parent().(protoreflect.MessageDescriptor).Name(),
				existing.Name(),
			)
		}
		seenNumbers[field.Number()] = field
	}
	return nil
}

// GetAllFields returns fields from the message, its extend chain, and augment fragments.
func GetAllFields(all []protoreflect.FileDescriptor, msg protoreflect.MessageDescriptor) []protoreflect.FieldDescriptor {
	extended := GetExtendedMessagesIn(all, msg)
	var result []protoreflect.FieldDescriptor
	for _, d := range extended {
		result = append(result, GetMemberFields(all, d)...)
	}
	result = append(result, GetMemberFields(all, msg)...)
	return result
}

func fileDependencies(fd protoreflect.FileDescriptor) []protoreflect.FileDescriptor {
	deps := make([]protoreflect.FileDescriptor, fd.Imports().Len())
	for i := 0; i < fd.Imports().Len(); i++ {
		deps[i] = fd.Imports().Get(i).FileDescriptor
	}
	return deps
}

// Option predicates exported for generators.
var (
	HasFileJava     = hasFileJava
	HasFileTs       = hasFileTs
	HasFileGo       = hasFileGo
	HasMessageGo    = hasMessageGo
	HasEnumGo       = hasEnumGo
	HasFieldGo      = hasFieldGo
	HasEnumValueGo  = hasEnumValueGo
	HasMessageOpt   = hasMessageOpt
	HasMessageJava  = hasMessageJava
	HasMessageTs    = hasMessageTs
	HasEnumOpt      = hasEnumOpt
	HasEnumJava     = hasEnumJava
	HasEnumTs       = hasEnumTs
	HasFieldOpt     = hasFieldOpt
	HasFieldJava    = hasFieldJava
	HasFieldTs      = hasFieldTs
	HasEnumValueOpt = hasEnumValueOpt
)
