package javagen

import (
	"fmt"
	"strings"
	"sync"
	"unicode"

	"github.com/jinganix/webpb/plugin/internal/core"
	"github.com/jinganix/webpb/plugin/internal/template"
	"google.golang.org/protobuf/reflect/protoreflect"
)

var (
	engineOnce   sync.Once
	sharedEngine *template.Engine
	engineErr    error
)

func sharedJavaEngine() (*template.Engine, error) {
	engineOnce.Do(func() {
		sharedEngine, engineErr = template.NewJavaEngine()
	})
	return sharedEngine, engineErr
}

// Generator generates Java source files.
type Generator struct{}

// NewGenerator creates a Java generator.
func NewGenerator() *Generator {
	return &Generator{}
}

// Generate generates Java files for a protobuf file.
func (g *Generator) Generate(fd protoreflect.FileDescriptor, allFiles []protoreflect.FileDescriptor) (map[string]string, error) {
	if _, err := sharedJavaEngine(); err != nil {
		return nil, err
	}
	javaPackage := GetJavaPackage(fd)
	if shouldIgnore(javaPackage) {
		return map[string]string{}, nil
	}
	if err := validateJavaPackage(javaPackage); err != nil {
		return nil, err
	}
	if err := validateDefaultPackageReferences(fd, allFiles, javaPackage); err != nil {
		return nil, err
	}
	fileMap := map[string]string{}
	addFile := func(name, content string) error {
		if existing, ok := fileMap[name]; ok && existing != content {
			return fmt.Errorf("duplicate output file %s in %s: derived Java type names collide, rename the proto types", name, fd.Path())
		}
		fileMap[name] = content
		return nil
	}
	messages := fd.Messages()
	for i := 0; i < messages.Len(); i++ {
		descriptor := messages.Get(i)
		msgGen, err := NewMessageGenerator(fd, allFiles)
		if err != nil {
			return nil, fmt.Errorf("failed to parse: %s: %w", fd.Path(), err)
		}
		content, err := msgGen.Generate(descriptor)
		if err != nil {
			return nil, fmt.Errorf("failed to parse: %s message %s: %w", fd.Path(), descriptor.Name(), err)
		}
		if content == "" {
			continue
		}
		if err := addFile(javaFilename(javaPackage, string(descriptor.Name())), content); err != nil {
			return nil, err
		}
	}
	enums := fd.Enums()
	for i := 0; i < enums.Len(); i++ {
		enumDescriptor := enums.Get(i)
		name := string(enumDescriptor.Name())
		for _, spec := range []struct {
			suffix string
			tmpl   string
		}{
			{"", "enum"},
			{"Values", "enum.values"},
			{"Names", "enum.names"},
		} {
			enumGen, err := NewEnumGenerator(fd)
			if err != nil {
				return nil, fmt.Errorf("failed to parse: %s: %w", fd.Path(), err)
			}
			content, err := enumGen.Generate(enumDescriptor, spec.tmpl)
			if err != nil {
				return nil, fmt.Errorf("failed to parse: %s: %w", fd.Path(), err)
			}
			if err := addFile(javaFilename(javaPackage, name+spec.suffix), content); err != nil {
				return nil, err
			}
		}
	}
	return fileMap, nil
}

// validateJavaPackage rejects java_package values whose segments are
// not usable Java identifiers (keywords like "class", leading digits,
// empty segments): the generated `package com.class;` line would not
// compile. An empty package (default package) stays allowed.
func validateJavaPackage(javaPackage string) error {
	if javaPackage == "" {
		return nil
	}
	for _, segment := range strings.Split(javaPackage, ".") {
		if segment == "" {
			return fmt.Errorf("invalid Java package %q: empty segment, fix the java_package option", javaPackage)
		}
		if _, ok := javaKeywords[segment]; ok {
			return fmt.Errorf("invalid Java package %q: segment %q is a Java keyword, fix the java_package option", javaPackage, segment)
		}
		for i, r := range segment {
			isLetter := r == '_' || r == '$' || unicode.IsLetter(r)
			isDigit := unicode.IsDigit(r)
			if !isLetter && !(i > 0 && isDigit) {
				return fmt.Errorf("invalid Java package %q: segment %q is not a valid Java identifier, fix the java_package option", javaPackage, segment)
			}
		}
	}
	return nil
}

// validateDefaultPackageReferences rejects generated references from a
// named Java package to a type declared without a java_package (the
// default/unnamed package): javac forbids named-package code from
// referencing unnamed-package types, so the emitted source could never
// compile and the user had no way to supply the missing type (webpb
// generates it). Set a java_package on the declaring file instead.
func validateDefaultPackageReferences(fd protoreflect.FileDescriptor, allFiles []protoreflect.FileDescriptor, javaPackage string) error {
	if javaPackage == "" {
		return nil
	}
	checkFile := func(owner protoreflect.FileDescriptor, what string) error {
		if owner == nil || owner.Path() == fd.Path() {
			return nil
		}
		// Well-known google.protobuf types render opaque in Java
		// (except Any, which maps to the runtime marker), so a missing
		// java_package there never reaches the emitted source.
		if pkg := string(owner.Package()); pkg == "google.protobuf" || strings.HasPrefix(pkg, "google.protobuf.") {
			return nil
		}
		if GetJavaPackage(owner) == "" {
			return fmt.Errorf("%s in %s is declared without a java_package (default package): a class in package %s cannot reference it; set java_package on %s", what, owner.Path(), javaPackage, owner.Path())
		}
		return nil
	}
	checkType := func(desc protoreflect.Descriptor) error {
		if desc == nil {
			return nil
		}
		pf := desc.ParentFile()
		if pf == nil {
			pf = core.ResolveDeclaringFile(allFiles, desc)
		}
		return checkFile(pf, "type "+string(desc.FullName()))
	}
	var walk func(msg protoreflect.MessageDescriptor) error
	walk = func(msg protoreflect.MessageDescriptor) error {
		opt := core.GetMessageOpts(msg, core.HasMessageOpt).GetOpt()
		if extends := opt.GetExtends(); extends != "" {
			if resolved := core.ResolveMessagePreferFile(allFiles, msg, extends); resolved != nil {
				if err := checkType(resolved); err != nil {
					return err
				}
			}
		}
		for _, field := range core.GetMemberFields(allFiles, msg) {
			if err := checkFile(field.ParentFile(), "field "+string(field.FullName())); err != nil {
				return err
			}
			if err := checkType(field.Message()); err != nil {
				return err
			}
			if err := checkType(field.Enum()); err != nil {
				return err
			}
			if field.IsMap() {
				// The map entry is declared beside the field, but its
				// value type may live in another (default-package) file.
				value := core.GetMapValueDescriptor(field)
				if err := checkType(value.Message()); err != nil {
					return err
				}
				if err := checkType(value.Enum()); err != nil {
					return err
				}
			}
		}
		for i := 0; i < msg.Messages().Len(); i++ {
			if err := walk(msg.Messages().Get(i)); err != nil {
				return err
			}
		}
		for i := 0; i < msg.Enums().Len(); i++ {
			if err := checkType(msg.Enums().Get(i)); err != nil {
				return err
			}
		}
		return nil
	}
	for i := 0; i < fd.Messages().Len(); i++ {
		if err := walk(fd.Messages().Get(i)); err != nil {
			return err
		}
	}
	return nil
}

func shouldIgnore(packageName string) bool {
	// Exact package or a subpackage: a bare prefix match also silences
	// unrelated packages such as com.google.protobufish.
	isIgnored := func(prefix string) bool {
		return packageName == prefix || strings.HasPrefix(packageName, prefix+".")
	}
	return isIgnored("com.google.protobuf") ||
		isIgnored("io.github.jinganix.webpb.utilities.descriptor")
}

func javaFilename(javaPackage, className string) string {
	return strings.ReplaceAll(javaPackage, ".", "/") + "/" + className + ".java"
}
