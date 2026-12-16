package core

import (
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	webpb "github.com/jinganix/webpb/plugin/gen/webpb"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Built-in Java templates (jakarta.validation style).
const (
	DefaultJavaRequiredTemplate = "@NotNull"
	DefaultJavaNotBlankTemplate = "@NotBlank"
	DefaultJavaSizeTemplate     = "@Size(min = {{min}}, max = {{max}})"
	DefaultJavaMinTemplate      = "@Min({{value}})"
	DefaultJavaMaxTemplate      = "@Max({{value}})"
	DefaultJavaDecimalMin       = "@DecimalMin(value = \"{{value}}\")"
	DefaultJavaDecimalMax       = "@DecimalMax(value = \"{{value}}\")"
	DefaultJavaPatternTemplate  = "@Pattern(regexp = \"{{value}}\")"
	DefaultJavaEmailTemplate    = "@Email"
	DefaultJavaValidTemplate    = "@Valid"
)

// Built-in TS templates (class-validator style).
const (
	DefaultTsRequiredTemplate     = "@IsDefined()"
	DefaultTsNotBlankTemplate     = "@IsNotEmpty()"
	DefaultTsLengthTemplate       = "@Length({{min}}, {{max}})"
	DefaultTsMinLengthTemplate    = "@MinLength({{value}})"
	DefaultTsMaxLengthTemplate    = "@MaxLength({{value}})"
	DefaultTsArrayMinSizeTemplate = "@ArrayMinSize({{value}})"
	DefaultTsArrayMaxSizeTemplate = "@ArrayMaxSize({{value}})"
	DefaultTsMinTemplate          = "@Min({{value}})"
	DefaultTsMaxTemplate          = "@Max({{value}})"
	DefaultTsPatternTemplate      = "@Matches(/{{value}}/{{flags}})"
	DefaultTsEmailTemplate        = "@IsEmail()"
	DefaultTsValidTemplate        = "@ValidateNested()"
	DefaultTsValidateNestedEach   = "@ValidateNested({ each: true })"
)

// Built-in Go templates (go-playground/validator tag fragments).
const (
	DefaultGoRequiredTemplate = "required"
	DefaultGoNotBlankTemplate = "required"
	DefaultGoMinLenTemplate   = "min={{value}}"
	DefaultGoMaxLenTemplate   = "max={{value}}"
	DefaultGoMinTemplate      = "gte={{value}}"
	DefaultGoMaxTemplate      = "lte={{value}}"
	DefaultGoPatternTemplate  = ""
	DefaultGoEmailTemplate    = "email"
	DefaultGoDiveTemplate     = "dive"
)

// GetFieldValidation returns the language-agnostic validation of a field.
func GetFieldValidation(field protoreflect.FieldDescriptor) *webpb.FieldValidation {
	return GetFieldOpts(field, HasFieldOpt).GetOpt().GetValid()
}

// Presence helpers (protoc-gen-go for this file exposes only Getters).
func hasPresence(valid *webpb.FieldValidation, name protoreflect.Name) bool {
	if valid == nil {
		return false
	}
	fd := valid.ProtoReflect().Descriptor().Fields().ByName(name)
	return fd != nil && valid.ProtoReflect().Has(fd)
}

func hasMinLen(valid *webpb.FieldValidation) bool  { return hasPresence(valid, "min_len") }
func hasMaxLen(valid *webpb.FieldValidation) bool  { return hasPresence(valid, "max_len") }
func hasMin(valid *webpb.FieldValidation) bool     { return hasPresence(valid, "min") }
func hasMax(valid *webpb.FieldValidation) bool     { return hasPresence(valid, "max") }
func hasPattern(valid *webpb.FieldValidation) bool { return hasPresence(valid, "pattern") }

// ResolveJavaValidationMapping merges WebpbOptions defaults, file-level
// overrides and built-in defaults into a complete mapping.
func ResolveJavaValidationMapping(fd protoreflect.FileDescriptor) *webpb.JavaValidationMapping {
	webpbMapping := GetWebpbFileOpts(fd, HasFileJava).GetJava().GetValidation()
	fileMapping := GetFileOpts(fd, HasFileJava).GetJava().GetValidation()
	pick := func(webpbVal, fileVal, def string) string {
		if fileVal != "" {
			return fileVal
		}
		if webpbVal != "" {
			return webpbVal
		}
		return def
	}
	return &webpb.JavaValidationMapping{
		RequiredTemplate: proto.String(pick(webpbMapping.GetRequiredTemplate(), fileMapping.GetRequiredTemplate(), DefaultJavaRequiredTemplate)),
		NotBlankTemplate: proto.String(pick(webpbMapping.GetNotBlankTemplate(), fileMapping.GetNotBlankTemplate(), DefaultJavaNotBlankTemplate)),
		SizeTemplate:     proto.String(pick(webpbMapping.GetSizeTemplate(), fileMapping.GetSizeTemplate(), DefaultJavaSizeTemplate)),
		MinTemplate:      proto.String(pick(webpbMapping.GetMinTemplate(), fileMapping.GetMinTemplate(), DefaultJavaMinTemplate)),
		MaxTemplate:      proto.String(pick(webpbMapping.GetMaxTemplate(), fileMapping.GetMaxTemplate(), DefaultJavaMaxTemplate)),
		PatternTemplate:  proto.String(pick(webpbMapping.GetPatternTemplate(), fileMapping.GetPatternTemplate(), DefaultJavaPatternTemplate)),
		EmailTemplate:    proto.String(pick(webpbMapping.GetEmailTemplate(), fileMapping.GetEmailTemplate(), DefaultJavaEmailTemplate)),
		ValidTemplate:    proto.String(pick(webpbMapping.GetValidTemplate(), fileMapping.GetValidTemplate(), DefaultJavaValidTemplate)),
	}
}

// ResolveTsValidationDecoratorsEnabled reports whether class-validator
// decorators should be emitted (file-level or shared WebpbOptions opt-in).
func ResolveTsValidationDecoratorsEnabled(fd protoreflect.FileDescriptor) bool {
	return GetWebpbFileOpts(fd, HasFileTs).GetTs().GetValidationDecorators() ||
		GetFileOpts(fd, HasFileTs).GetTs().GetValidationDecorators()
}

// ResolveTsValidationObjectEnabled reports whether the framework-neutral
// `<Message>Validation` descriptor object should be emitted.
func ResolveTsValidationObjectEnabled(fd protoreflect.FileDescriptor) bool {
	return GetWebpbFileOpts(fd, HasFileTs).GetTs().GetValidationObject() ||
		GetFileOpts(fd, HasFileTs).GetTs().GetValidationObject()
}

// TsFieldValidationRule is the framework-neutral view of FieldValidation
// used by the TS `<Message>Validation` descriptor object. Only constraints
// actually declared are populated; the TS renderer omits the rest.
type TsFieldValidationRule struct {
	Required, NotBlank, Email, Valid bool
	HasMinLen, HasMaxLen             bool
	MinLen, MaxLen                   int64
	HasMin, HasMax                   bool
	Min, Max                         string
	HasPattern                       bool
	Pattern, PatternFlags            string
}

// TsValidationRule extracts the neutral rule for a field, or nil when the
// field declares no validation constraints.
func TsValidationRule(valid *webpb.FieldValidation) *TsFieldValidationRule {
	if valid == nil {
		return nil
	}
	rule := &TsFieldValidationRule{}
	empty := true
	if valid.GetRequired() {
		rule.Required = true
		empty = false
	}
	if valid.GetNotBlank() {
		rule.NotBlank = true
		empty = false
	}
	if hasMinLen(valid) {
		rule.HasMinLen = true
		rule.MinLen = valid.GetMinLen()
		empty = false
	}
	if hasMaxLen(valid) {
		rule.HasMaxLen = true
		rule.MaxLen = valid.GetMaxLen()
		empty = false
	}
	if hasMin(valid) {
		rule.HasMin = true
		rule.Min = valid.GetMin()
		empty = false
	}
	if hasMax(valid) {
		rule.HasMax = true
		rule.Max = valid.GetMax()
		empty = false
	}
	if hasPattern(valid) {
		rule.HasPattern = true
		rule.Pattern = valid.GetPattern()
		rule.PatternFlags = valid.GetPatternFlags()
		empty = false
	}
	if valid.GetEmail() {
		rule.Email = true
		empty = false
	}
	if valid.GetValid() {
		rule.Valid = true
		empty = false
	}
	if empty {
		return nil
	}
	return rule
}

// quoteTsString renders a value as a double-quoted TS string literal.
// strconv.Quote is not JS-safe: it emits \a for the bell character,
// which JavaScript reads as a plain "a", silently rewriting e.g. a
// validation pattern containing a bell. Control characters are emitted
// as \uXXXX instead, and invalid UTF-8 bytes as their Latin-1 code
// points (matching the tsgen escaper).
func quoteTsString(value string) string {
	var b strings.Builder
	b.WriteByte('"')
	for len(value) > 0 {
		r, size := utf8.DecodeRuneInString(value)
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
	b.WriteByte('"')
	return b.String()
}

// formatTsNumber renders a proto string bound as a TS numeric literal when
// that literal denotes exactly the declared value, otherwise as a quoted
// string. The neutral validation rule declares min/max as number | string,
// so keeping the descriptor text is safe for values a JS Number cannot hold.
func formatTsNumber(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if num, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		if num > maxSafeInteger || num < -maxSafeInteger {
			return quoteTsString(trimmed)
		}
		return strconv.FormatInt(num, 10)
	}
	if num, err := strconv.ParseUint(trimmed, 10, 64); err == nil {
		if num > maxSafeInteger {
			return quoteTsString(trimmed)
		}
		return strconv.FormatUint(num, 10)
	}
	if num, err := strconv.ParseFloat(trimmed, 64); err == nil && !isNonFinite(num) {
		rendered := strconv.FormatFloat(num, 'g', -1, 64)
		// A long decimal can round to a shorter one (0.10000000000000000001
		// -> 0.1). Two adjacent bounds may then render identically and
		// silently change the rule. Compare exact rationals before
		// choosing a number literal; otherwise keep the original text.
		exact, okExact := new(big.Rat).SetString(trimmed)
		emitted, okEmitted := new(big.Rat).SetString(rendered)
		if okExact && okEmitted && exact.Cmp(emitted) == 0 {
			return rendered
		}
		return quoteTsString(trimmed)
	}
	return quoteTsString(raw)
}

// maxSafeInteger is Number.MAX_SAFE_INTEGER: beyond it JS numbers cannot
// represent consecutive integers, so a bound must stay a string.
const maxSafeInteger = 9007199254740991

func isNonFinite(f float64) bool {
	return math.IsInf(f, 0) || math.IsNaN(f)
}

// canonicalIntBound renders an integral bound in plain decimal. The
// proto string may carry leading zeros or a '+' sign ("010", "+5"),
// which validateNumericBound accepts as decimal; spliced verbatim into
// a Java @Min/@Max literal, "08" does not compile and "010" reads as
// octal 8, so integral bounds are re-rendered canonically. Non-integral
// values (float bounds routed to decimal-string templates) pass through
// trimmed and unchanged.
func canonicalIntBound(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if num, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return strconv.FormatInt(num, 10)
	}
	if num, err := strconv.ParseUint(trimmed, 10, 64); err == nil {
		return strconv.FormatUint(num, 10)
	}
	return trimmed
}

// canonicalTsBound renders a bound as a JS numeric literal: integral
// bounds canonically (see canonicalIntBound), float bounds as the
// shortest decimal that round-trips. A leading-zero float such as
// "010.50" or "01e3" is a TS syntax error (TS1121/TS1489) when
// spliced into a decorator verbatim. Unparseable values pass through
// trimmed (validation rejects them before rendering).
func canonicalTsBound(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if num, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return strconv.FormatInt(num, 10)
	}
	if num, err := strconv.ParseUint(trimmed, 10, 64); err == nil {
		return strconv.FormatUint(num, 10)
	}
	if num, err := strconv.ParseFloat(trimmed, 64); err == nil && !isNonFinite(num) {
		return strconv.FormatFloat(num, 'g', -1, 64)
	}
	return trimmed
}

// usesUnsupportedRegexpFeature reports whether a pattern uses lookahead,
// lookbehind or backreferences. Go's RE2 engine rejects those, but they
// are valid in the Java and JavaScript engines the other generators emit
// for, so the shared validation must not reject them outright.
func usesUnsupportedRegexpFeature(pattern string) bool {
	for _, prefix := range []string{"(?=", "(?!", "(?<=", "(?<!"} {
		if strings.Contains(pattern, prefix) {
			return true
		}
	}
	for i := 0; i+1 < len(pattern); i++ {
		if pattern[i] == '\\' && pattern[i+1] >= '1' && pattern[i+1] <= '9' {
			return true
		}
		// Named backreference \k<name>: valid in Java/JavaScript,
		// rejected by RE2 like the numeric forms above. Without this
		// the shared compile check rejected portable patterns outright.
		if pattern[i] == '\\' && pattern[i+1] == 'k' && i+2 < len(pattern) && pattern[i+2] == '<' {
			return true
		}
	}
	return false
}

// GoRegexpUnsupported reports whether Go's RE2 engine cannot compile
// the pattern (lookahead, backreferences, ...). Such a pattern spliced
// into a Go validate struct tag panics when the user runs their
// validator, so the Go generator rejects it like the comma case.
func GoRegexpUnsupported(pattern string) bool {
	_, err := regexp.Compile(pattern)
	return err != nil
}

// escapeTsPatternValue escapes a descriptor pattern for embedding in a
// TS regex literal (the default @Matches(/.../) template): an unescaped
// `/` would terminate the literal early, and a literal newline is a
// syntax error inside one.
func escapeTsPatternValue(pattern string) string {
	var b strings.Builder
	escaped := false
	for _, r := range pattern {
		switch {
		case r == '\n':
			b.WriteString(`\n`)
			escaped = false
		case r == '\r':
			b.WriteString(`\r`)
			escaped = false
		case r == '\u2028':
			b.WriteString(`\u2028`)
			escaped = false
		case r == '\u2029':
			b.WriteString(`\u2029`)
			escaped = false
		case r == '/' && !escaped:
			b.WriteString(`\/`)
			escaped = false
		case r == '\\':
			b.WriteRune(r)
			escaped = !escaped
		default:
			b.WriteRune(r)
			escaped = false
		}
	}
	return b.String()
}

// FormatTsValidationRule renders a rule as a TS object literal, e.g.
// `{ required: true, minLen: 1, maxLen: 64 }`.
func FormatTsValidationRule(rule *TsFieldValidationRule) string {
	var parts []string
	if rule.Required {
		parts = append(parts, "required: true")
	}
	if rule.NotBlank {
		parts = append(parts, "notBlank: true")
	}
	if rule.HasMinLen {
		parts = append(parts, "minLen: "+strconv.FormatInt(rule.MinLen, 10))
	}
	if rule.HasMaxLen {
		parts = append(parts, "maxLen: "+strconv.FormatInt(rule.MaxLen, 10))
	}
	if rule.HasMin {
		parts = append(parts, "min: "+formatTsNumber(rule.Min))
	}
	if rule.HasMax {
		parts = append(parts, "max: "+formatTsNumber(rule.Max))
	}
	if rule.HasPattern {
		parts = append(parts, "pattern: "+quoteTsString(rule.Pattern))
		if flags := sanitizeTsFlags(rule.PatternFlags); flags != "" {
			parts = append(parts, "patternFlags: "+quoteTsString(flags))
		}
	}
	if rule.Email {
		parts = append(parts, "email: true")
	}
	if rule.Valid {
		parts = append(parts, "valid: true")
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}

// ResolveTsValidationMapping merges TS validation templates.
func ResolveTsValidationMapping(fd protoreflect.FileDescriptor) *webpb.TsValidationMapping {
	webpbMapping := GetWebpbFileOpts(fd, HasFileTs).GetTs().GetValidation()
	fileMapping := GetFileOpts(fd, HasFileTs).GetTs().GetValidation()
	pick := func(webpbVal, fileVal, def string) string {
		if fileVal != "" {
			return fileVal
		}
		if webpbVal != "" {
			return webpbVal
		}
		return def
	}
	return &webpb.TsValidationMapping{
		RequiredTemplate:     proto.String(pick(webpbMapping.GetRequiredTemplate(), fileMapping.GetRequiredTemplate(), DefaultTsRequiredTemplate)),
		NotBlankTemplate:     proto.String(pick(webpbMapping.GetNotBlankTemplate(), fileMapping.GetNotBlankTemplate(), DefaultTsNotBlankTemplate)),
		LengthTemplate:       proto.String(pick(webpbMapping.GetLengthTemplate(), fileMapping.GetLengthTemplate(), DefaultTsLengthTemplate)),
		MinLengthTemplate:    proto.String(pick(webpbMapping.GetMinLengthTemplate(), fileMapping.GetMinLengthTemplate(), DefaultTsMinLengthTemplate)),
		MaxLengthTemplate:    proto.String(pick(webpbMapping.GetMaxLengthTemplate(), fileMapping.GetMaxLengthTemplate(), DefaultTsMaxLengthTemplate)),
		ArrayMinSizeTemplate: proto.String(pick(webpbMapping.GetArrayMinSizeTemplate(), fileMapping.GetArrayMinSizeTemplate(), DefaultTsArrayMinSizeTemplate)),
		ArrayMaxSizeTemplate: proto.String(pick(webpbMapping.GetArrayMaxSizeTemplate(), fileMapping.GetArrayMaxSizeTemplate(), DefaultTsArrayMaxSizeTemplate)),
		MinTemplate:          proto.String(pick(webpbMapping.GetMinTemplate(), fileMapping.GetMinTemplate(), DefaultTsMinTemplate)),
		MaxTemplate:          proto.String(pick(webpbMapping.GetMaxTemplate(), fileMapping.GetMaxTemplate(), DefaultTsMaxTemplate)),
		PatternTemplate:      proto.String(pick(webpbMapping.GetPatternTemplate(), fileMapping.GetPatternTemplate(), DefaultTsPatternTemplate)),
		EmailTemplate:        proto.String(pick(webpbMapping.GetEmailTemplate(), fileMapping.GetEmailTemplate(), DefaultTsEmailTemplate)),
		ValidTemplate:        proto.String(pick(webpbMapping.GetValidTemplate(), fileMapping.GetValidTemplate(), DefaultTsValidTemplate)),
	}
}

// ResolveGoValidationMapping merges Go validation templates.
func ResolveGoValidationMapping(fd protoreflect.FileDescriptor) *webpb.GoValidationMapping {
	webpbMapping := GetWebpbFileOpts(fd, HasFileGo).GetGo().GetValidation()
	fileMapping := GetFileOpts(fd, HasFileGo).GetGo().GetValidation()
	pick := func(webpbVal, fileVal, def string) string {
		if fileVal != "" {
			return fileVal
		}
		if webpbVal != "" {
			return webpbVal
		}
		return def
	}
	return &webpb.GoValidationMapping{
		RequiredTemplate: proto.String(pick(webpbMapping.GetRequiredTemplate(), fileMapping.GetRequiredTemplate(), DefaultGoRequiredTemplate)),
		NotBlankTemplate: proto.String(pick(webpbMapping.GetNotBlankTemplate(), fileMapping.GetNotBlankTemplate(), DefaultGoNotBlankTemplate)),
		MinLenTemplate:   proto.String(pick(webpbMapping.GetMinLenTemplate(), fileMapping.GetMinLenTemplate(), DefaultGoMinLenTemplate)),
		MaxLenTemplate:   proto.String(pick(webpbMapping.GetMaxLenTemplate(), fileMapping.GetMaxLenTemplate(), DefaultGoMaxLenTemplate)),
		MinTemplate:      proto.String(pick(webpbMapping.GetMinTemplate(), fileMapping.GetMinTemplate(), DefaultGoMinTemplate)),
		MaxTemplate:      proto.String(pick(webpbMapping.GetMaxTemplate(), fileMapping.GetMaxTemplate(), DefaultGoMaxTemplate)),
		PatternTemplate:  proto.String(pick(webpbMapping.GetPatternTemplate(), fileMapping.GetPatternTemplate(), DefaultGoPatternTemplate)),
		EmailTemplate:    proto.String(pick(webpbMapping.GetEmailTemplate(), fileMapping.GetEmailTemplate(), DefaultGoEmailTemplate)),
		ValidTemplate:    proto.String(pick(webpbMapping.GetValidTemplate(), fileMapping.GetValidTemplate(), DefaultGoDiveTemplate)),
	}
}

var missingParamPattern = regexp.MustCompile(`,?\s*[A-Za-z_][A-Za-z0-9_]*\s*=\s*"?\{\{[^}]+\}\}"?`)

var templatePlaceholderPattern = regexp.MustCompile(`\{\{([^{}]*)\}\}`)

// validateTemplatePlaceholders rejects a user validation template that
// references a placeholder the renderer never substitutes (a typo like
// {{bogus}} or {{valeu}}): renderTemplate silently drops `key = {{x}}`
// pairs referencing missing values, which turned
// `@Pattern(regexp = {{bogus}})` into an uncompilable `@Pattern()` and a
// Go `regex={{bogus}}` tag into silently dropped validation.
func validateTemplatePlaceholders(name, template string, allowed map[string]struct{}) error {
	for _, m := range templatePlaceholderPattern.FindAllStringSubmatch(template, -1) {
		if _, ok := allowed[m[1]]; !ok {
			return fmt.Errorf("invalid %s %q: unknown placeholder {{%s}}", name, template, m[1])
		}
	}
	residual := templatePlaceholderPattern.ReplaceAllString(template, "")
	if strings.Contains(residual, "{{") || strings.Contains(residual, "}}") {
		return fmt.Errorf("invalid %s %q: unbalanced placeholder braces", name, template)
	}
	return nil
}

func ph(names ...string) map[string]struct{} {
	out := make(map[string]struct{}, len(names))
	for _, n := range names {
		out[n] = struct{}{}
	}
	return out
}

// ValidateJavaValidationMapping rejects unknown placeholders in the
// resolved Java validation templates.
func ValidateJavaValidationMapping(mapping *webpb.JavaValidationMapping) error {
	if mapping == nil {
		return nil
	}
	for _, tc := range []struct {
		name, template string
		allowed        map[string]struct{}
	}{
		{"java required_template", mapping.GetRequiredTemplate(), ph()},
		{"java not_blank_template", mapping.GetNotBlankTemplate(), ph()},
		{"java size_template", mapping.GetSizeTemplate(), ph("min", "max")},
		{"java min_template", mapping.GetMinTemplate(), ph("value")},
		{"java max_template", mapping.GetMaxTemplate(), ph("value")},
		{"java pattern_template", mapping.GetPatternTemplate(), ph("value", "flags")},
		{"java email_template", mapping.GetEmailTemplate(), ph()},
		{"java valid_template", mapping.GetValidTemplate(), ph()},
	} {
		if err := validateTemplatePlaceholders(tc.name, tc.template, tc.allowed); err != nil {
			return err
		}
	}
	return nil
}

// ValidateTsValidationMapping rejects unknown placeholders in the
// resolved TS validation templates.
func ValidateTsValidationMapping(mapping *webpb.TsValidationMapping) error {
	if mapping == nil {
		return nil
	}
	for _, tc := range []struct {
		name, template string
		allowed        map[string]struct{}
	}{
		{"ts required_template", mapping.GetRequiredTemplate(), ph()},
		{"ts not_blank_template", mapping.GetNotBlankTemplate(), ph()},
		{"ts length_template", mapping.GetLengthTemplate(), ph("min", "max")},
		{"ts min_length_template", mapping.GetMinLengthTemplate(), ph("value")},
		{"ts max_length_template", mapping.GetMaxLengthTemplate(), ph("value")},
		{"ts array_min_size_template", mapping.GetArrayMinSizeTemplate(), ph("value")},
		{"ts array_max_size_template", mapping.GetArrayMaxSizeTemplate(), ph("value")},
		{"ts min_template", mapping.GetMinTemplate(), ph("value")},
		{"ts max_template", mapping.GetMaxTemplate(), ph("value")},
		{"ts pattern_template", mapping.GetPatternTemplate(), ph("value", "flags")},
		{"ts email_template", mapping.GetEmailTemplate(), ph()},
		{"ts valid_template", mapping.GetValidTemplate(), ph()},
	} {
		if err := validateTemplatePlaceholders(tc.name, tc.template, tc.allowed); err != nil {
			return err
		}
	}
	return nil
}

// ValidateGoValidationMapping rejects unknown placeholders in the
// resolved Go validation templates. The Go renderer always substitutes
// {{value}} (empty for flag-style templates), so it is allowed anywhere.
func ValidateGoValidationMapping(mapping *webpb.GoValidationMapping) error {
	if mapping == nil {
		return nil
	}
	for _, tc := range []struct {
		name, template string
		allowed        map[string]struct{}
	}{
		{"go required_template", mapping.GetRequiredTemplate(), ph("value")},
		{"go not_blank_template", mapping.GetNotBlankTemplate(), ph("value")},
		{"go min_len_template", mapping.GetMinLenTemplate(), ph("value")},
		{"go max_len_template", mapping.GetMaxLenTemplate(), ph("value")},
		{"go min_template", mapping.GetMinTemplate(), ph("value")},
		{"go max_template", mapping.GetMaxTemplate(), ph("value")},
		{"go pattern_template", mapping.GetPatternTemplate(), ph("value")},
		{"go email_template", mapping.GetEmailTemplate(), ph("value")},
		{"go valid_template", mapping.GetValidTemplate(), ph("value")},
	} {
		if err := validateTemplatePlaceholders(tc.name, tc.template, tc.allowed); err != nil {
			return err
		}
	}
	return nil
}

// renderTemplate substitutes {{value}}/{{min}}/{{max}}/{{flags}} and drops
// key-value pairs whose placeholder had no value. It also cleans up
// dangling commas left behind.
func renderTemplate(template string, values map[string]string) string {
	out := template
	for key, value := range values {
		out = strings.ReplaceAll(out, "{{"+key+"}}", value)
	}
	// Drop pairs referencing missing placeholders.
	out = missingParamPattern.ReplaceAllString(out, "")
	// Clean dangling commas inside parens/brackets.
	out = regexp.MustCompile(`\(\s*,\s*`).ReplaceAllString(out, "(")
	out = regexp.MustCompile(`\[\s*,\s*`).ReplaceAllString(out, "[")
	out = regexp.MustCompile(`\s*,\s*\)`).ReplaceAllString(out, ")")
	out = regexp.MustCompile(`\s*,\s*\]`).ReplaceAllString(out, "]")
	out = regexp.MustCompile(`,\s*,`).ReplaceAllString(out, ",")
	// Empty regex flags cleanup for TS /{{value}}/{{flags}} -> /{{value}}/ :
	// only the leftover `//)` collapses; a blanket `//` -> `/` rule would
	// corrupt patterns containing `//` (e.g. URLs) and eat valid slashes.
	out = strings.ReplaceAll(out, "//)", "/)")
	out = strings.TrimSpace(out)
	return out
}

// escapeJavaStringContent escapes a descriptor string value for embedding in
// a Java string literal (without the surrounding quotes), so the regex
// engine receives exactly the descriptor value. A raw substitution would let
// Java's own literal unescaping eat one level: a descriptor `\\d` would reach
// the engine as `\d`, diverging from the TS validation object and the
// `@Matches(/.../)` decorator, which both deliver the descriptor value.
// EscapeJavaStringContent escapes a string for embedding in a Java string
// literal (without the surrounding quotes).
func EscapeJavaStringContent(value string) string {
	return escapeJavaStringContent(value)
}

func escapeJavaStringContent(value string) string {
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
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if strconv.IsPrint(r) {
				b.WriteRune(r)
			} else {
				fmt.Fprintf(&b, `\u%04x`, r)
			}
		}
		value = value[size:]
	}
	return b.String()
}

// javaBoundNeedsDecimal reports whether an integral bound exceeds what a
// bare Java long literal can hold (@Min(18446744073709551615) does not
// compile); such bounds must use the string-valued Decimal templates.
func javaBoundNeedsDecimal(field protoreflect.FieldDescriptor, value string) bool {
	switch field.Kind() {
	case protoreflect.Uint32Kind, protoreflect.Uint64Kind, protoreflect.Fixed32Kind, protoreflect.Fixed64Kind:
		num, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
		return err == nil && num > math.MaxInt64
	}
	return false
}

// isFloatKind reports whether numeric bounds should use DecimalMin/DecimalMax.
func isFloatKind(kind protoreflect.Kind) bool {
	return kind == protoreflect.FloatKind || kind == protoreflect.DoubleKind
}

// RenderJavaFieldValidation renders FieldValidation into Java annotation
// strings (still requiring ImportAnnotation for import handling).
func RenderJavaFieldValidation(field protoreflect.FieldDescriptor, valid *webpb.FieldValidation, mapping *webpb.JavaValidationMapping) []string {
	if valid == nil {
		return nil
	}
	var out []string
	if valid.GetRequired() && mapping.GetRequiredTemplate() != "" {
		out = append(out, renderTemplate(mapping.GetRequiredTemplate(), map[string]string{}))
	}
	if valid.GetNotBlank() && mapping.GetNotBlankTemplate() != "" {
		out = append(out, renderTemplate(mapping.GetNotBlankTemplate(), map[string]string{}))
	}
	if hasMinLen(valid) || hasMaxLen(valid) {
		values := map[string]string{}
		if hasMinLen(valid) {
			values["min"] = strconv.FormatInt(valid.GetMinLen(), 10)
		}
		if hasMaxLen(valid) {
			values["max"] = strconv.FormatInt(valid.GetMaxLen(), 10)
		}
		if rendered := renderTemplate(mapping.GetSizeTemplate(), values); rendered != "" {
			out = append(out, rendered)
		}
	}
	if hasMin(valid) {
		template := mapping.GetMinTemplate()
		if mapping.GetMinTemplate() == DefaultJavaMinTemplate && (isFloatKind(field.Kind()) || javaBoundNeedsDecimal(field, valid.GetMin())) {
			template = DefaultJavaDecimalMin
		}
		out = append(out, renderTemplate(template, map[string]string{"value": canonicalIntBound(valid.GetMin())}))
	}
	if hasMax(valid) {
		template := mapping.GetMaxTemplate()
		if mapping.GetMaxTemplate() == DefaultJavaMaxTemplate && (isFloatKind(field.Kind()) || javaBoundNeedsDecimal(field, valid.GetMax())) {
			template = DefaultJavaDecimalMax
		}
		out = append(out, renderTemplate(template, map[string]string{"value": canonicalIntBound(valid.GetMax())}))
	}
	if hasPattern(valid) {
		values := map[string]string{"value": escapeJavaStringContent(valid.GetPattern())}
		javaFlags := javaPatternFlags(valid.GetPatternFlags())
		if javaFlags != "" {
			values["flags"] = javaFlags
		}
		rendered := renderTemplate(mapping.GetPatternTemplate(), values)
		// Default template has no {{flags}} slot: append flags attribute.
		if javaFlags != "" && !strings.Contains(mapping.GetPatternTemplate(), "{{flags}}") {
			rendered = strings.TrimSuffix(rendered, ")") + ", flags = " + javaFlags + ")"
		}
		if rendered != "" {
			out = append(out, rendered)
		}
	}
	if valid.GetEmail() && mapping.GetEmailTemplate() != "" {
		out = append(out, renderTemplate(mapping.GetEmailTemplate(), map[string]string{}))
	}
	if valid.GetValid() && mapping.GetValidTemplate() != "" {
		out = append(out, renderTemplate(mapping.GetValidTemplate(), map[string]string{}))
	}
	return out
}

// javaPatternFlags converts generic flags ("i", "im", "i,m", or
// "CASE_INSENSITIVE") into a Java Pattern.Flag expression. JavaScript
// flags without a Java equivalent (g = global, y = sticky) are dropped.
func javaPatternFlags(flags string) string {
	flags = strings.TrimSpace(flags)
	if flags == "" {
		return ""
	}
	short := map[string]string{
		"i": "CASE_INSENSITIVE",
		"m": "MULTILINE",
		"s": "DOTALL",
		"u": "UNICODE_CASE",
		"x": "COMMENTS",
		"d": "UNIX_LINES",
	}
	// Letters JS accepts in a flags string that have no Java Pattern.Flag:
	// g/y are match-state flags, v (unicodeSets) has no Java equivalent;
	// without this, v falls through to a nonexistent Pattern.Flag.V.
	unmappable := map[string]struct{}{"g": {}, "y": {}, "v": {}}
	var names []string
	addToken := func(part string) {
		part = strings.TrimSpace(part)
		if part == "" {
			return
		}
		if len(part) > 1 && isAllShortFlags(part, short, unmappable) {
			for _, r := range strings.ToLower(part) {
				letter := string(r)
				if full, ok := short[letter]; ok {
					names = append(names, "Pattern.Flag."+full)
				}
			}
			return
		}
		if full, ok := short[strings.ToLower(part)]; ok && len(part) == 1 {
			names = append(names, "Pattern.Flag."+full)
			return
		}
		if _, skip := unmappable[strings.ToLower(part)]; skip && len(part) == 1 {
			return
		}
		names = append(names, "Pattern.Flag."+strings.ToUpper(part))
	}
	if strings.Contains(flags, ",") || strings.Contains(flags, " ") {
		for _, part := range strings.FieldsFunc(flags, func(r rune) bool { return r == ',' || r == ' ' }) {
			addToken(part)
		}
	} else {
		addToken(flags)
	}
	if len(names) == 0 {
		return ""
	}
	if len(names) == 1 {
		return names[0]
	}
	return "{ " + strings.Join(names, ", ") + " }"
}

func isAllShortFlags(part string, short map[string]string, unmappable map[string]struct{}) bool {
	for _, r := range strings.ToLower(part) {
		letter := string(r)
		if _, ok := short[letter]; ok {
			continue
		}
		if _, skip := unmappable[letter]; skip {
			continue
		}
		return false
	}
	return true
}

// IsCollectionField reports whether min_len/max_len describe a collection.
func IsCollectionField(field protoreflect.FieldDescriptor) bool {
	return field.IsMap() || field.Cardinality() == protoreflect.Repeated
}

// RenderTsFieldValidation renders FieldValidation into TS decorators.
func RenderTsFieldValidation(field protoreflect.FieldDescriptor, valid *webpb.FieldValidation, mapping *webpb.TsValidationMapping) []string {
	if valid == nil {
		return nil
	}
	var out []string
	if valid.GetRequired() && mapping.GetRequiredTemplate() != "" {
		out = append(out, renderTemplate(mapping.GetRequiredTemplate(), map[string]string{}))
	}
	if valid.GetNotBlank() && mapping.GetNotBlankTemplate() != "" {
		out = append(out, renderTemplate(mapping.GetNotBlankTemplate(), map[string]string{}))
	}
	if hasMinLen(valid) || hasMaxLen(valid) {
		// Map fields are TS Records, not arrays: class-validator's
		// ArrayMinSize/ArrayMaxSize require a real array and would fail
		// every value, and @Length requires a string. The neutral
		// validation object still carries the constraint; emit no
		// decorator for maps (mirrors the Go pattern-template skip).
		if field.IsMap() {
			// no size decorator
		} else if IsCollectionField(field) {
			if hasMinLen(valid) {
				out = append(out, renderTemplate(mapping.GetArrayMinSizeTemplate(), map[string]string{"value": strconv.FormatInt(valid.GetMinLen(), 10)}))
			}
			if hasMaxLen(valid) {
				out = append(out, renderTemplate(mapping.GetArrayMaxSizeTemplate(), map[string]string{"value": strconv.FormatInt(valid.GetMaxLen(), 10)}))
			}
		} else if hasMinLen(valid) && hasMaxLen(valid) {
			out = append(out, renderTemplate(mapping.GetLengthTemplate(), map[string]string{
				"min": strconv.FormatInt(valid.GetMinLen(), 10),
				"max": strconv.FormatInt(valid.GetMaxLen(), 10),
			}))
		} else if hasMinLen(valid) {
			out = append(out, renderTemplate(mapping.GetMinLengthTemplate(), map[string]string{"value": strconv.FormatInt(valid.GetMinLen(), 10)}))
		} else {
			out = append(out, renderTemplate(mapping.GetMaxLengthTemplate(), map[string]string{"value": strconv.FormatInt(valid.GetMaxLen(), 10)}))
		}
	}
	if hasMin(valid) {
		out = append(out, renderTemplate(mapping.GetMinTemplate(), map[string]string{"value": canonicalTsBound(valid.GetMin())}))
	}
	if hasMax(valid) {
		out = append(out, renderTemplate(mapping.GetMaxTemplate(), map[string]string{"value": canonicalTsBound(valid.GetMax())}))
	}
	if hasPattern(valid) {
		rendered := renderTemplate(mapping.GetPatternTemplate(), map[string]string{
			"value": escapeTsPatternValue(valid.GetPattern()),
			"flags": sanitizeTsFlags(valid.GetPatternFlags()),
		})
		// Drop empty flag segment left by the default /{{value}}/{{flags}} shape.
		rendered = strings.ReplaceAll(rendered, "//)", "/)")
		if rendered != "" {
			out = append(out, rendered)
		}
	}
	if valid.GetEmail() && mapping.GetEmailTemplate() != "" {
		out = append(out, renderTemplate(mapping.GetEmailTemplate(), map[string]string{}))
	}
	if valid.GetValid() {
		if field.IsMap() && mapping.GetValidTemplate() == DefaultTsValidTemplate {
			// ValidateNested cannot cascade into Record values; emitting
			// it would silently validate nothing. Skip like map sizes.
		} else if IsCollectionField(field) && mapping.GetValidTemplate() == DefaultTsValidTemplate {
			out = append(out, DefaultTsValidateNestedEach)
		} else if mapping.GetValidTemplate() != "" {
			out = append(out, renderTemplate(mapping.GetValidTemplate(), map[string]string{}))
		}
	}
	return out
}

// GoRegexpValue renders the validate-tag pattern value: RE2 has no
// separate flags channel, so the portable generic flags (i/m/s/x,
// or their Java long names) become a leading inline flag group.
// Without this a pattern_flags="i" constraint silently validated
// case-sensitively in Go while Java/TS honored it. Flags with no
// RE2 equivalent (d/g/u/v/y, Java-only names) are dropped, matching
// the TS sanitizer's treatment of unmappable letters.
func GoRegexpValue(valid *webpb.FieldValidation) string {
	pattern := valid.GetPattern()
	var flags []byte
	seen := map[byte]struct{}{}
	add := func(c byte) {
		if _, dup := seen[c]; dup {
			return
		}
		seen[c] = struct{}{}
		flags = append(flags, c)
	}
	javaNames := map[string]byte{
		"CASE_INSENSITIVE": 'i', "MULTILINE": 'm', "DOTALL": 's', "COMMENTS": 'x',
	}
	for _, token := range strings.FieldsFunc(valid.GetPatternFlags(), func(r rune) bool { return r == ',' || r == ' ' }) {
		if letter, ok := javaNames[token]; ok {
			add(letter)
			continue
		}
		allLetters := token != ""
		for i := 0; i < len(token); i++ {
			if !strings.ContainsRune(validPatternFlagLetters, rune(token[i])) {
				allLetters = false
				break
			}
		}
		if !allLetters {
			continue
		}
		for i := 0; i < len(token); i++ {
			switch token[i] {
			case 'i', 'm', 's', 'x':
				add(token[i])
			}
		}
	}
	if len(flags) == 0 {
		return pattern
	}
	return "(?" + string(flags) + ")" + pattern
}

// RenderGoValidateTag renders FieldValidation into validator tag fragments.
func RenderGoValidateTag(field protoreflect.FieldDescriptor, valid *webpb.FieldValidation, mapping *webpb.GoValidationMapping) string {
	if valid == nil {
		return ""
	}
	var parts []string
	add := func(template, value string) {
		if template == "" {
			return
		}
		parts = append(parts, renderTemplate(template, map[string]string{"value": value}))
	}
	if valid.GetRequired() {
		add(mapping.GetRequiredTemplate(), "")
	}
	if valid.GetNotBlank() {
		add(mapping.GetNotBlankTemplate(), "")
	}
	if hasMinLen(valid) {
		add(mapping.GetMinLenTemplate(), strconv.FormatInt(valid.GetMinLen(), 10))
	}
	if hasMaxLen(valid) {
		add(mapping.GetMaxLenTemplate(), strconv.FormatInt(valid.GetMaxLen(), 10))
	}
	if hasMin(valid) {
		add(mapping.GetMinTemplate(), canonicalIntBound(valid.GetMin()))
	}
	if hasMax(valid) {
		add(mapping.GetMaxTemplate(), canonicalIntBound(valid.GetMax()))
	}
	if hasPattern(valid) {
		add(mapping.GetPatternTemplate(), GoRegexpValue(valid))
	}
	if valid.GetEmail() {
		add(mapping.GetEmailTemplate(), "")
	}
	if valid.GetValid() && IsCollectionField(field) {
		add(mapping.GetValidTemplate(), "")
	}
	seen := map[string]struct{}{}
	var deduped []string
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if _, ok := seen[part]; ok {
			continue
		}
		seen[part] = struct{}{}
		deduped = append(deduped, part)
	}
	return strings.Join(deduped, ",")
}

// javaPatternFlagNames are the long-form Java Pattern.Flag names accepted
// in pattern_flags alongside JS-style single letters.
var javaPatternFlagNames = map[string]struct{}{
	"CASE_INSENSITIVE": {}, "MULTILINE": {}, "DOTALL": {}, "UNICODE_CASE": {},
	"COMMENTS": {}, "UNIX_LINES": {}, "LITERAL": {}, "CANON_EQ": {},
	"UNICODE_CHARACTER_CLASS": {},
}

// validPatternFlagLetters are the single-letter flags any target accepts:
// the JS set (d,g,i,m,s,u,v,y) plus "x", which only Java maps (COMMENTS).
const validPatternFlagLetters = "dgimsuvyx"

// sanitizeTsFlags reduces generic pattern_flags to the subset a JS regex
// literal accepts: unknown/Java-only letters (x) are dropped and
// duplicates removed, since /x/ii and /x/q are syntax errors in TS.
// The stateful match flags g and y are dropped too (like javaPatternFlags
// and GoRegexpValue): a validation regex is reused across test() calls,
// and /pat/g alternates true/false on the same input as lastIndex
// advances, so keeping them makes validation nondeterministic.
func sanitizeTsFlags(flags string) string {
	const jsFlags = "dimsuv"
	var b strings.Builder
	seen := map[rune]struct{}{}
	for _, token := range strings.FieldsFunc(flags, func(r rune) bool { return r == ',' || r == ' ' }) {
		if _, isJavaName := javaPatternFlagNames[token]; isJavaName {
			continue
		}
		for _, r := range token {
			if !strings.ContainsRune(jsFlags, r) {
				continue
			}
			if _, dup := seen[r]; dup {
				continue
			}
			seen[r] = struct{}{}
			b.WriteRune(r)
		}
	}
	return b.String()
}

func validatePatternFlags(flags string) error {
	hasU, hasV := false, false
	for _, token := range strings.FieldsFunc(flags, func(r rune) bool { return r == ',' || r == ' ' }) {
		if _, ok := javaPatternFlagNames[token]; ok {
			continue
		}
		for _, r := range token {
			if !strings.ContainsRune(validPatternFlagLetters, r) {
				return fmt.Errorf("invalid pattern flag %q", token)
			}
			if r == 'u' {
				hasU = true
			}
			if r == 'v' {
				hasV = true
			}
		}
	}
	// JavaScript rejects the u+v combination outright (the two unicode
	// modes are mutually exclusive); emitting /pat/uv would be a
	// SyntaxError in the TS literal and in new RegExp(pattern, flags).
	if hasU && hasV {
		return fmt.Errorf("invalid pattern flags %q: 'u' and 'v' cannot be combined", flags)
	}
	return nil
}

var strictDecimalBoundPattern = regexp.MustCompile(`^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$`)

// validateNumericBound rejects min/max values no target can emit: each
// generator splices the bound into an annotation/tag verbatim, so an
// unparseable bound (or a fractional bound on an integral field, which
// Java @Min cannot compile) would produce broken source.
func validateNumericBound(field protoreflect.FieldDescriptor, name, value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("invalid validation for field %s: %s is empty", field.Name(), name)
	}
	switch field.Kind() {
	case protoreflect.Int32Kind, protoreflect.Int64Kind, protoreflect.Sint32Kind,
		protoreflect.Sint64Kind, protoreflect.Sfixed32Kind, protoreflect.Sfixed64Kind:
		if _, err := strconv.ParseInt(trimmed, 10, 64); err != nil {
			return fmt.Errorf("invalid validation for field %s: %s %q is not an integer bound", field.Name(), name, value)
		}
		return nil
	case protoreflect.Uint32Kind, protoreflect.Uint64Kind, protoreflect.Fixed32Kind, protoreflect.Fixed64Kind:
		if _, err := strconv.ParseUint(trimmed, 10, 64); err != nil {
			return fmt.Errorf("invalid validation for field %s: %s %q is not an integer bound", field.Name(), name, value)
		}
		return nil
	default:
		// ParseFloat also accepts hex floats (0x1p4) and underscore
		// separators (1_0), which Java @DecimalMin (BigDecimal) and TS
		// numeric literals cannot parse; require a strict decimal form.
		if !strictDecimalBoundPattern.MatchString(trimmed) {
			return fmt.Errorf("invalid validation for field %s: %s %q is not a numeric bound", field.Name(), name, value)
		}
		return nil
	}
}

// stripCharClasses removes [...] contents so dialect checks do not
// false-positive on pattern text inside a character class.
func stripCharClasses(pattern string) string {
	var b strings.Builder
	inClass := false
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c == '\\' && i+1 < len(pattern) {
			if !inClass {
				b.WriteString(pattern[i : i+2])
			}
			i++
			continue
		}
		if c == '[' {
			inClass = true
			continue
		}
		if c == ']' {
			inClass = false
			continue
		}
		if !inClass {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// hasUnsupportedInlineFlags reports whether the (char-class-stripped)
// pattern contains a bare inline flag directive ((?i), (?i-m))
// or a (?flags:...) group using modifiers beyond i/m/s, neither of
// which a JavaScript regex parser accepts. Escaped literal "(?"
// sequences and (?<name>...) named groups are not flag directives.
func hasUnsupportedInlineFlags(pattern string) bool {
	isLetter := func(c byte) bool {
		return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	for i := 0; i+1 < len(pattern); i++ {
		if pattern[i] == '\\' {
			i++
			continue
		}
		if pattern[i] != '(' || pattern[i+1] != '?' {
			continue
		}
		j := i + 2
		for j < len(pattern) && isLetter(pattern[j]) {
			j++
		}
		// Collect the flag letters on both sides of an optional '-'.
		flags := pattern[i+2 : j]
		hasDash := false
		if j < len(pattern) && pattern[j] == '-' {
			hasDash = true
			j++
			start := j
			for j < len(pattern) && isLetter(pattern[j]) {
				j++
			}
			flags += pattern[start:j]
		}
		if j >= len(pattern) {
			continue
		}
		switch pattern[j] {
		case ')':
			// Bare directive: JS has no such form at all.
			if flags != "" || hasDash {
				return true
			}
		case ':':
			// Group form exists in JS, but only i/m/s modifiers.
			if flags == "" && !hasDash {
				continue // (?:...) non-capturing group
			}
			seen := map[rune]struct{}{}
			for _, r := range flags {
				if r != 'i' && r != 'm' && r != 's' {
					return true
				}
				// JavaScript rejects a repeated flag letter in a flag
				// group ((?ii:a), (?i-i:a)) as a SyntaxError, while
				// RE2 and Java accept them silently.
				if _, dup := seen[r]; dup {
					return true
				}
				seen[r] = struct{}{}
			}
		}
	}
	return false
}

// isJSUPunctEscape reports whether the escaped byte is ASCII
// punctuation that JavaScript-u rejects as an identity escape.
// The u flag allows escaping only syntax characters
// ($()*+.?/[\]^{|}) plus '-' inside a character class.
func isJSUPunctEscape(c byte, inClass bool) bool {
	isPunct := c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
	if !isPunct {
		return false
	}
	if strings.IndexByte(`$()*+.?/[\]^{|}`, c) >= 0 {
		return false
	}
	return !(inClass && c == '-')
}

// nonPortableRegexpFeature scans a pattern (already known to compile
// under RE2, or to use only lookaround/backreference features RE2
// rejects) for constructs whose meaning differs across the Go, Java
// and JavaScript engines the generators emit for. RE2 accepts several
// spellings the others reject or read differently: group names Java
// forbids (digit-led, underscore) and duplicates, \p{...} property
// escapes JavaScript only honors under the u flag (and script names
// Java rejects outright), \Q..\E literal quoting and \A/\z anchors
// JavaScript reads as plain letters, \x{..} hex escapes JavaScript
// reads as a quantified "x", {,n} quantifiers Java rejects, \b{..}
// assertions, \k<name> references to groups JavaScript/Java have
// not defined yet, \a (bell in Go/Java, plain 'a' in JavaScript),
// bare \0 (illegal octal in Java), numeric references to groups
// that do not exist (never-matching in Java, octal in JavaScript),
// and character-class constructs the engines parse differently
// (nested/POSIX classes, '&&' intersection, a leading literal ']').
// Returns a short description of the first offender.
func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// isControlEscapeLetter reports whether c may follow \c in a control
// escape (an ASCII letter, or one of @ [ \ ] ^ _ ? per ECMA/Java).
func isControlEscapeLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || strings.IndexByte("@[\\]^_?", c) >= 0
}

// hasStackedQuantifier reports whether a quantifier directly follows
// another quantifier (a++, a{2}+, a**): Java reads the trailing '+' as
// a possessive quantifier, but no JavaScript engine accepts the form
// ("Nothing to repeat"). RE2 rejects it outright, so plain patterns
// already fail the shared compile check; this catches the form when a
// lookahead/backreference elsewhere in the pattern bypasses that check
// (see usesUnsupportedRegexpFeature). Lazy markers (a+?, a??) and
// grouping ((a+)+) stay legal everywhere.
func hasStackedQuantifier(pattern string) bool {
	isDigit := func(c byte) bool { return c >= '0' && c <= '9' }
	for i := 0; i < len(pattern); {
		c := pattern[i]
		switch {
		case c == '\\':
			i += 2
		case c == '[':
			i++
			if i < len(pattern) && pattern[i] == '^' {
				i++
			}
			if i < len(pattern) && pattern[i] == ']' {
				i++
			}
			for i < len(pattern) && pattern[i] != ']' {
				if pattern[i] == '\\' {
					i++
				}
				i++
			}
			if i < len(pattern) {
				i++
			}
		case c == '(' && i+1 < len(pattern) && pattern[i+1] == '?':
			j := i + 2
			if j < len(pattern) && pattern[j] == '<' {
				for j < len(pattern) && pattern[j] != '>' {
					j++
				}
			} else {
				for j < len(pattern) && pattern[j] != ':' && pattern[j] != ')' && pattern[j] != '>' && pattern[j] != '=' && pattern[j] != '!' {
					j++
				}
			}
			if j < len(pattern) {
				j++
			}
			i = j
		case c == '*' || c == '+' || c == '?' || c == '{':
			end := i + 1
			if c == '{' {
				j := i + 1
				start := j
				for j < len(pattern) && isDigit(pattern[j]) {
					j++
				}
				valid := j > start
				if valid && j < len(pattern) && pattern[j] == ',' {
					j++
					for j < len(pattern) && isDigit(pattern[j]) {
						j++
					}
				}
				if !valid || j >= len(pattern) || pattern[j] != '}' {
					i++
					continue
				}
				end = j + 1
			}
			if end < len(pattern) && pattern[end] == '?' {
				end++
			}
			if end < len(pattern) && (pattern[end] == '+' || pattern[end] == '*' || pattern[end] == '?' || pattern[end] == '{') {
				return true
			}
			i = end
		default:
			i++
		}
	}
	return false
}

// numericStringGreater compares unsigned decimal strings without
// converting to an integer, so counts beyond int64 range compare
// correctly (a{99999999999999999999} overflows every parser).
func numericStringGreater(a, b string) bool {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return len(a) > len(b)
	}
	return a > b
}

// classAtomAt parses one character-class atom at pattern[i]: a literal
// rune, a single-character escape (value reported when known), or a
// class escape such as \d or \p{Lu} (kind 3). Returns the known rune
// value (kind 1), an unknown single character (kind 2), or a class
// escape (kind 3), plus the byte length consumed.
func classAtomAt(pattern string, i int) (rune, int, int) {
	if pattern[i] != '\\' {
		r, size := utf8.DecodeRuneInString(pattern[i:])
		if r == utf8.RuneError && size == 1 {
			return rune(pattern[i]), 1, 1
		}
		return r, 1, size
	}
	if i+1 >= len(pattern) {
		return 0, 2, 1
	}
	next := pattern[i+1]
	switch next {
	case 'd', 'D', 's', 'S', 'w', 'W':
		return 0, 3, 2
	case 'p', 'P':
		if i+2 < len(pattern) && pattern[i+2] == '{' {
			if end := strings.IndexByte(pattern[i+3:], '}'); end >= 0 {
				return 0, 3, 3 + end + 1
			}
			return 0, 3, 2
		}
		if i+2 < len(pattern) {
			return 0, 3, 3
		}
		return 0, 3, 2
	case 'n':
		return '\n', 1, 2
	case 'r':
		return '\r', 1, 2
	case 't':
		return '\t', 1, 2
	case 'f':
		return '\f', 1, 2
	case 'v':
		return '\v', 1, 2
	case 'a':
		return '\a', 1, 2
	case 'b':
		return '\b', 1, 2
	case 'x':
		if i+3 < len(pattern) && isHexDigit(pattern[i+2]) && isHexDigit(pattern[i+3]) {
			v, _ := strconv.ParseInt(pattern[i+2:i+4], 16, 32)
			return rune(v), 1, 4
		}
		return 0, 2, 2
	case 'u':
		if i+5 < len(pattern) && isHexDigit(pattern[i+2]) && isHexDigit(pattern[i+3]) && isHexDigit(pattern[i+4]) && isHexDigit(pattern[i+5]) {
			v, _ := strconv.ParseInt(pattern[i+2:i+6], 16, 32)
			return rune(v), 1, 6
		}
		return 0, 2, 2
	case 'k':
		if i+2 < len(pattern) && pattern[i+2] == '<' {
			if end := strings.IndexByte(pattern[i+3:], '>'); end >= 0 {
				return 0, 2, 3 + end + 1
			}
		}
		return 0, 2, 2
	case 'c':
		if i+2 < len(pattern) {
			return 0, 2, 3
		}
		return 0, 2, 2
	default:
		if next >= '1' && next <= '9' {
			return 0, 2, 2
		}
		if next == '0' {
			v, consumed := 0, 0
			for j := i + 1; j < len(pattern) && consumed < 3 && pattern[j] >= '0' && pattern[j] <= '7'; j++ {
				v = v*8 + int(pattern[j]-'0')
				consumed++
			}
			return rune(v), 1, consumed + 1
		}
		if next >= 'a' && next <= 'z' || next >= 'A' && next <= 'Z' {
			return 0, 2, 2
		}
		return rune(next), 1, 2
	}
}

// invalidRegexpSyntax reports syntax that no target engine accepts:
// unbalanced groups or character classes, a trailing backslash, a
// quantifier with nothing to repeat (including quantified anchors
// and word-boundary assertions, which JavaScript rejects), a counted
// repetition whose bounds are out of order or exceed Java's int
// range, and character-class ranges that are reversed or have a
// class escape as an endpoint. Go's RE2 compile check in
// ValidateFieldValidation already rejects these, but it is skipped
// entirely when the pattern uses lookahead or backreferences (which
// RE2 cannot compile but Java/JavaScript can), so without this scan
// (?=a)b{3,2} reached a TS regex literal that is a SyntaxError and a
// Java @Pattern that throws at validator startup.
func invalidRegexpSyntax(pattern string) string {
	// groupStack holds one frame per open group; true marks a
	// lookbehind group (?<=...) / (?<!...), which needs special
	// quantifier handling at the closing paren (see the ')' case).
	var groupStack []bool
	prevAtom := false
	for i := 0; i < len(pattern); {
		c := pattern[i]
		switch {
		case c == '\\':
			if i+1 >= len(pattern) {
				return "trailing backslash at end of pattern is not valid in any target engine"
			}
			next := pattern[i+1]
			i += 2
			switch next {
			case 'b', 'B':
				prevAtom = false
			case 'p', 'P':
				if i < len(pattern) && pattern[i] == '{' {
					if end := strings.IndexByte(pattern[i:], '}'); end >= 0 {
						i += end + 1
					}
				} else if i < len(pattern) {
					i++
				}
				prevAtom = true
			case 'x':
				if i < len(pattern) && pattern[i] == '{' {
					if end := strings.IndexByte(pattern[i:], '}'); end >= 0 {
						i += end + 1
					}
				} else {
					for n := 0; n < 2 && i < len(pattern) && isHexDigit(pattern[i]); n++ {
						i++
					}
				}
				prevAtom = true
			case 'u':
				if i < len(pattern) && pattern[i] == '{' {
					if end := strings.IndexByte(pattern[i:], '}'); end >= 0 {
						i += end + 1
					}
				} else {
					for n := 0; n < 4 && i < len(pattern) && isHexDigit(pattern[i]); n++ {
						i++
					}
				}
				prevAtom = true
			case 'k':
				if i < len(pattern) && pattern[i] == '<' {
					if end := strings.IndexByte(pattern[i:], '>'); end >= 0 {
						i += end + 1
					}
				}
				prevAtom = true
			case 'c':
				if i < len(pattern) {
					i++
				}
				prevAtom = true
			default:
				prevAtom = true
			}
		case c == '[':
			msg, end := scanRegexpClass(pattern, i)
			if msg != "" {
				return msg
			}
			i = end
			prevAtom = true
		case c == '(':
			if i+2 < len(pattern) && pattern[i+1] == '?' && pattern[i+2] == '(' {
				return "conditional group (?(...)) is not portable to JavaScript"
			}
			if i+1 < len(pattern) && pattern[i+1] == '?' {
				j := i + 2
				if j < len(pattern) && pattern[j] == '<' && j+1 < len(pattern) && pattern[j+1] != '=' && pattern[j+1] != '!' {
					end := strings.IndexByte(pattern[j:], '>')
					if end < 0 {
						return "unterminated named group (?<..."
					}
					groupStack = append(groupStack, false)
					i = j + end + 1
					prevAtom = false
					continue
				}
				if j < len(pattern) && (pattern[j] == '=' || pattern[j] == '!') {
					groupStack = append(groupStack, false)
					i = j + 1
					prevAtom = false
					continue
				}
				if j+1 < len(pattern) && pattern[j] == '<' && (pattern[j+1] == '=' || pattern[j+1] == '!') {
					groupStack = append(groupStack, true)
					i = j + 2
					prevAtom = false
					continue
				}
				// Flag / non-capturing / atomic header: letters, '-',
				// '>' up to ':' (group) or ')' (bare directive).
				for j < len(pattern) && (pattern[j] >= 'a' && pattern[j] <= 'z' || pattern[j] >= 'A' && pattern[j] <= 'Z' || pattern[j] == '-' || pattern[j] == '>') {
					j++
				}
				if j < len(pattern) && pattern[j] == ':' {
					groupStack = append(groupStack, false)
					i = j + 1
				} else if j < len(pattern) && pattern[j] == ')' {
					i = j + 1 // bare directive (?i): no atom follows
				} else {
					groupStack = append(groupStack, false)
					i++
				}
				prevAtom = false
				continue
			}
			groupStack = append(groupStack, false)
			i++
			prevAtom = false
		case c == ')':
			if len(groupStack) == 0 {
				return "unbalanced parentheses: unmatched ')' is not valid in any target engine"
			}
			isLookbehind := groupStack[len(groupStack)-1]
			groupStack = groupStack[:len(groupStack)-1]
			i++
			if isLookbehind {
				// A quantifier directly on a lookbehind ((?<=a)+) is a
				// SyntaxError in JavaScript ("Invalid quantifier"),
				// even though Java accepts it; like ^/$, a lookbehind
				// assertion is not a quantifiable atom.
				prevAtom = false
				continue
			}
			// An unbounded quantifier (+, *, {n,}) on a group inside a
			// lookbehind has no obvious maximum length for Java's
			// Pattern, which throws at compile time; JavaScript
			// accepts the form. Single-character and bounded forms
			// ((?<=a+), (?<=(ab){2})) are fine in both.
			inLookbehind := false
			for _, frame := range groupStack {
				if frame {
					inLookbehind = true
					break
				}
			}
			if inLookbehind && i < len(pattern) {
				if pattern[i] == '+' || pattern[i] == '*' {
					return "unbounded quantifier on a group inside a look-behind has no obvious maximum length: Java rejects it, wrap the group contents in a bounded form"
				}
				if pattern[i] == '{' {
					j := i + 1
					start := j
					for j < len(pattern) && pattern[j] >= '0' && pattern[j] <= '9' {
						j++
					}
					if j > start && j+1 < len(pattern) && pattern[j] == ',' && pattern[j+1] == '}' {
						return "unbounded quantifier on a group inside a look-behind has no obvious maximum length: Java rejects it, wrap the group contents in a bounded form"
					}
				}
			}
			prevAtom = true
		case c == '|':
			i++
			prevAtom = false
		case c == '*' || c == '+' || c == '?':
			if !prevAtom {
				return "quantifier " + string(c) + " has nothing to repeat: a quantifier must follow an atom, and anchors/assertions cannot be quantified in JavaScript"
			}
			i++
			if i < len(pattern) && pattern[i] == '?' {
				i++ // lazy marker
			}
			prevAtom = false
		case c == '{':
			j := i + 1
			minStart := j
			for j < len(pattern) && pattern[j] >= '0' && pattern[j] <= '9' {
				j++
			}
			min := pattern[minStart:j]
			max := ""
			if j < len(pattern) && pattern[j] == ',' {
				j++
				maxStart := j
				for j < len(pattern) && pattern[j] >= '0' && pattern[j] <= '9' {
					j++
				}
				max = pattern[maxStart:j]
			}
			if min == "" || j >= len(pattern) || pattern[j] != '}' {
				// Malformed counted repetition: rejected by the
				// braces check in nonPortableRegexpFeature; treat
				// '{' as a literal here to avoid cascade errors.
				i++
				prevAtom = true
				continue
			}
			if !prevAtom {
				return "counted repetition {...} has nothing to repeat: a quantifier must follow an atom"
			}
			if max != "" && numericStringGreater(min, max) {
				return "counted repetition {" + min + "," + max + "} is out of order: minimum greater than maximum is rejected by Java and JavaScript"
			}
			if numericStringGreater(min, "2147483647") || numericStringGreater(max, "2147483647") {
				return "counted repetition bound exceeds the Java int range (2147483647) and is rejected by Java's Pattern engine"
			}
			i = j + 1
			if i < len(pattern) && pattern[i] == '?' {
				i++ // lazy marker
			}
			prevAtom = false
		case c == '^' || c == '$':
			i++
			prevAtom = false
		default:
			i++
			prevAtom = true
		}
	}
	if len(groupStack) != 0 {
		return "unbalanced parentheses: unclosed group is not valid in any target engine"
	}
	return ""
}

// scanRegexpClass validates one character class starting at
// pattern[start] == '[' and returns the index just past its closing
// ']'. Ranges are checked: a reversed range ([z-a]) or a range with
// a class escape as an endpoint ([a-\d]) is rejected by Java and Go
// while JavaScript reads it differently. prevKind tracks the last
// atom: 0 none, 1 known single, 2 unknown single, 3 class escape,
// 4 a just-completed range (a following '-' is then a literal).
func scanRegexpClass(pattern string, start int) (string, int) {
	j := start + 1
	if j < len(pattern) && pattern[j] == '^' {
		j++
	}
	prevKind := 0
	var prevVal rune
	first := true
	for j < len(pattern) {
		c := pattern[j]
		if c == ']' && !first {
			return "", j + 1
		}
		first = false
		if c == '-' && prevKind != 0 && prevKind != 4 && j+1 < len(pattern) && pattern[j+1] != ']' {
			val, kind, consumed := classAtomAt(pattern, j+1)
			if prevKind == 3 || kind == 3 {
				return "character class range with a class escape endpoint (\\d, \\w, ...) is not portable: Java and Go reject it, JavaScript reads the '-' literally", 0
			}
			if prevKind == 1 && kind == 1 && val < prevVal {
				return "character class range is out of order: the range start is greater than the range end, rejected by Java and JavaScript", 0
			}
			j += 1 + consumed
			prevKind = 4
			continue
		}
		val, kind, consumed := classAtomAt(pattern, j)
		prevVal = val
		if kind == 3 {
			prevKind = 3
		} else {
			prevKind = kind
		}
		j += consumed
	}
	return "unterminated character class: missing ']' is not valid in any target engine", 0
}

func nonPortableRegexpFeature(pattern, flags string) string {
	if hasStackedQuantifier(pattern) {
		return "possessive or stacked quantifier (a++, a{2}+) is not portable: JavaScript rejects a quantifier following a quantifier, wrap the quantified atom in a group to repeat it"
	}
	if msg := invalidRegexpSyntax(pattern); msg != "" {
		return msg
	}
	// The v flag enables the same unicode-mode escapes as u in
	// JavaScript (\p{...}, syntax-character identity escapes), so it
	// counts toward hasU for the checks below.
	hasU := false
	for _, token := range strings.FieldsFunc(flags, func(r rune) bool { return r == ',' || r == ' ' }) {
		if _, isJavaName := javaPatternFlagNames[token]; isJavaName {
			continue
		}
		if strings.ContainsAny(token, "uv") {
			hasU = true
		}
	}
	isCategoryName := func(name string) bool {
		// Only the short general-category codes (L, Lu, Nd, ...) mean
		// the same thing in Java, RE2 and JavaScript-with-u; script
		// names (Greek, Han) are rejected by Java's Pattern engine.
		if len(name) == 1 {
			return name[0] >= 'A' && name[0] <= 'Z'
		}
		return len(name) == 2 && name[0] >= 'A' && name[0] <= 'Z' && name[1] >= 'a' && name[1] <= 'z'
	}
	groups := map[string]struct{}{}
	groupCount := 0
	maxNumericRef := 0
	inClass := false
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c == '\\' && i+1 < len(pattern) {
			next := pattern[i+1]
			switch {
			case next == 'p' || next == 'P':
				if i+2 < len(pattern) && pattern[i+2] == '{' {
					end := strings.IndexByte(pattern[i+3:], '}')
					if end < 0 || !hasU || !isCategoryName(pattern[i+3:i+3+end]) {
						return "unicode property escape \\p{...} requires the u pattern flag and a general-category name"
					}
					i += 3 + end
				} else {
					return "single-letter unicode property escape \\pX is not portable: JavaScript requires the \\p{...} form with the u flag"
				}
			case next == 'a':
				return "escape \\a is not portable: JavaScript reads it as a literal a, not the bell character"
			case next == 'v':
				// Java reads \v as a vertical-whitespace class
				// ([\n\x0B\f\r\u0085\u2028\u2029] minus the space
				// share) while JavaScript and RE2 read the single
				// vertical-tab character, so even ASCII text such as
				// "a\nb" validates differently per generator.
				return "escape \\v is not portable: Java reads it as a vertical-whitespace class including newline, JavaScript/RE2 read only the vertical-tab character"
			case next == '0':
				// Java only accepts \0 as the start of an octal escape
				// (\0 followed by an octal digit); a bare \0 or \08 is
				// an illegal-octal PatternSyntaxException, and the u
				// flag bans the octal form in JavaScript too.
				if i+2 >= len(pattern) || pattern[i+2] < '0' || pattern[i+2] > '7' || hasU {
					return "escape \\0 is not portable: Java requires the octal form \\0<digit> and JavaScript-u bans octal escapes"
				}
				i++
			case inClass && next >= '1' && next <= '9':
				// A digit escape inside a class is an octal escape in
				// RE2/JavaScript (a SyntaxError under the u flag) but
				// an illegal backreference in Java ([\\1], [\\101] are
				// PatternSyntaxExceptions); digit-led octals must be
				// spelled \\x.. or \\0... to be portable.
				return "digit escape \\" + string(next) + " inside a character class is not portable: Java rejects backreference escapes in classes and JavaScript-u rejects octal escapes"
			case !inClass && next >= '1' && next <= '9':
				// \\10-style sequences are ambiguous: Java/JavaScript
				// read \\1 as a backreference followed by a literal
				// digit, RE2 always reads the octal escape.
				if i+2 < len(pattern) && pattern[i+2] >= '0' && pattern[i+2] <= '7' {
					return "ambiguous escape \\" + string(next) + string(pattern[i+2]) + " is not portable: Java/JavaScript read a backreference plus a literal digit, RE2 reads an octal escape"
				}
				if d := int(next - '0'); d > maxNumericRef {
					maxNumericRef = d
				}
				i++
			case next == 'Q' || next == 'E' || next == 'A' || next == 'z':
				return "escape \\" + string(next) + " is not portable: JavaScript reads it as a literal letter and Java rejects it inside a character class"
			case inClass && (next == 'b' || next == 'B'):
				// Java rejects \\b/\\B inside a class entirely;
				// JavaScript reads [\\b] as backspace, RE2 rejects it.
				return "escape \\" + string(next) + " inside a character class is not portable: Java rejects it, JavaScript reads a literal/backspace class"
			case next == 'x' && i+2 < len(pattern) && pattern[i+2] == '{':
				return "hex escape \\x{...} is not portable: JavaScript reads it as a quantified x"
			case next == 'x' && !(i+3 < len(pattern) && isHexDigit(pattern[i+2]) && isHexDigit(pattern[i+3])):
				return "hex escape \\x must be followed by two hex digits to be portable: Java rejects malformed hex escapes, JavaScript reads a literal x"
			case next == 'u' && i+2 < len(pattern) && pattern[i+2] == '{':
				return "unicode code point escape \\u{...} is not portable: Java rejects it and JavaScript requires the u flag for it"
			case next == 'u' && !(i+5 < len(pattern) && isHexDigit(pattern[i+2]) && isHexDigit(pattern[i+3]) && isHexDigit(pattern[i+4]) && isHexDigit(pattern[i+5])):
				return "unicode escape \\u must be followed by four hex digits to be portable: Java rejects malformed unicode escapes, JavaScript reads a literal u"
			case next == 'k' && (inClass || i+2 >= len(pattern) || pattern[i+2] != '<'):
				return "named backreference \\k is not portable in this form: Java and JavaScript require \\k<name> outside a character class"
			case !inClass && next == 'b' && i+2 < len(pattern) && pattern[i+2] == '{':
				return "boundary assertion \\b{...} is not portable to Java/JavaScript"
			case hasU && isJSUPunctEscape(next, inClass):
				// Identity escapes of non-syntax punctuation (\&, \!,
				// \:, ...) are literal text in RE2/Java/JavaScript
				// without the u flag, but a SyntaxError under
				// JavaScript-u, which only allows escaping syntax
				// characters (and '-' inside a class).
				return "identity escape \\" + string(next) + " is not portable under the u flag: JavaScript-u rejects escapes of non-syntax characters"
			case !inClass && next == 'k' && i+2 < len(pattern) && pattern[i+2] == '<':
				end := strings.IndexByte(pattern[i+3:], '>')
				if end < 0 {
					return "unterminated named backreference \\k<..."
				}
				if _, ok := groups[pattern[i+3:i+3+end]]; !ok {
					return "named backreference \\k<" + pattern[i+3:i+3+end] + "> to a group that is not defined earlier"
				}
				i += 3 + end
			case next == 'c' && (i+2 >= len(pattern) || !isControlEscapeLetter(pattern[i+2])):
				return "control escape \\c must be followed by a letter (or @ [ \\ ] ^ _ ?) to be portable"
			case next >= 'A' && next <= 'Z' || next >= 'a' && next <= 'z':
				// Letter escapes with no agreed meaning across the
				// engines (\\h/\\H/\\R/\\X/\\N/\\e are Java classes or
				// characters JavaScript reads as literal letters;
				// \\U/\\C/\\l/... are illegal in Java). RE2 rejects
				// all of these too, so plain patterns already fail the
				// compile check; listing them keeps a lookahead or
				// backreference elsewhere from bypassing that check.
				// Letters that survived the cases above have agreed
				// meanings (\\d \\s \\w \\b \\B \\f \\n \\r \\t \\v, valid
				// \\xHH/\\uHHHH, \\cX, \\k<name>).
				if !strings.ContainsRune("bBdDfnPrsStwWxukc", rune(next)) {
					return "escape \\" + string(next) + " is not portable: JavaScript reads it as a literal letter while Java/RE2 give it a different (or no) meaning"
				}
				i++
			default:
				i++
			}
			continue
		}
		if inClass {
			// An unescaped '[' inside a class opens a nested class in
			// RE2/Java (POSIX [[:alpha:]], intersection/subtraction
			// operands, literal '[' in [[]); JavaScript instead reads
			// it as a literal '[' that closes the class early, so the
			// same pattern matches different text (and is a
			// SyntaxError under the u flag). Escape it as \[.
			if c == '[' {
				return "nested character class or POSIX class (unescaped '[' inside '[...]') is not portable to JavaScript: escape a literal '[' as \\["
			}
			// '&&' is set intersection in Java ([a&&b] matches
			// nothing) but two literal '&' characters in RE2 and
			// JavaScript. Escape one as \& for the literal meaning.
			if c == '&' && i+1 < len(pattern) && pattern[i+1] == '&' {
				return "'&&' inside a character class is not portable: Java reads it as set intersection, Go/JavaScript as literal '&' characters"
			}
			if c == ']' {
				inClass = false
			}
			continue
		}
		switch c {
		case '[':
			// A ']' immediately after '[' or '[^' is a literal ']'
			// in RE2/Java ([]a] matches ']' or 'a'), but JavaScript
			// reads '[]' as an empty class that never matches and
			// '[^]' as any single character. Escape it as \].
			if i+1 < len(pattern) && pattern[i+1] == ']' {
				return "character class with a leading literal ']' is not portable to JavaScript: escape it as \\]"
			}
			if i+2 < len(pattern) && pattern[i+1] == '^' && pattern[i+2] == ']' {
				return "character class with a leading literal ']' is not portable to JavaScript: escape it as \\]"
			}
			inClass = true
		case '{':
			// Java accepts only well-formed counted closures {n}, {n,}
			// or {n,m} after an atom; every other unescaped '{'
			// ({,n}, {}, {b}, {1x}, unterminated {1) is an Illegal
			// repetition error there, while RE2 silently reads it as
			// literal text (and JavaScript-u rejects it outright).
			j := i + 1
			for j < len(pattern) && pattern[j] >= '0' && pattern[j] <= '9' {
				j++
			}
			valid := j > i+1
			if valid && j < len(pattern) && pattern[j] == ',' {
				j++
				for j < len(pattern) && pattern[j] >= '0' && pattern[j] <= '9' {
					j++
				}
			}
			if !valid || j >= len(pattern) || pattern[j] != '}' {
				return "malformed counted repetition {...} is not portable: Java rejects it and JavaScript reads it as literal text"
			}
			i = j
		case '(':
			if i+2 < len(pattern) && pattern[i+1] == '?' && pattern[i+2] == '>' {
				return "atomic group (?>...) is not portable to JavaScript: use a plain group"
			} else if i+3 < len(pattern) && pattern[i+1] == '?' && pattern[i+2] == '<' && pattern[i+3] != '=' && pattern[i+3] != '!' {
				end := strings.IndexByte(pattern[i+3:], '>')
				if end < 0 {
					return "unterminated named group (?<..."
				}
				name := pattern[i+3 : i+3+end]
				valid := name != ""
				for j := 0; j < len(name) && valid; j++ {
					ch := name[j]
					valid = ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || j > 0 && ch >= '0' && ch <= '9'
				}
				if !valid {
					return "group name " + name + " is not portable: Java requires a letter followed by letters or digits"
				}
				if _, dup := groups[name]; dup {
					return "duplicate group name " + name
				}
				groups[name] = struct{}{}
				groupCount++
				i += 3 + end
			} else if i+1 >= len(pattern) || pattern[i+1] != '?' {
				groupCount++
			}
		}
	}
	if maxNumericRef > groupCount {
		return "numeric backreference \\" + string(rune('0'+maxNumericRef)) + " refers to a group that does not exist (Java never matches it, JavaScript reads it as an octal escape)"
	}
	return ""
}

func isNumericKind(kind protoreflect.Kind) bool {
	switch kind {
	case protoreflect.Int32Kind, protoreflect.Int64Kind, protoreflect.Uint32Kind, protoreflect.Uint64Kind,
		protoreflect.Sint32Kind, protoreflect.Sint64Kind, protoreflect.Sfixed32Kind, protoreflect.Sfixed64Kind,
		protoreflect.Fixed32Kind, protoreflect.Fixed64Kind, protoreflect.FloatKind, protoreflect.DoubleKind:
		return true
	}
	return false
}

// ValidateFieldValidation performs basic sanity checks on constraints.
// httpMethods are the HTTP methods every generator can emit. The Java
// annotation processor splices the method verbatim into
// RequestMethod.<METHOD>, so emitting a token like "GE T" or a custom
// method like "BREW" would produce uncompilable controller code.
var httpMethods = map[string]struct{}{
	"GET": {}, "POST": {}, "PUT": {}, "DELETE": {},
	"PATCH": {}, "HEAD": {}, "OPTIONS": {}, "TRACE": {},
}

// ValidateHTTPMethod rejects message methods outside the supported set
// (case-insensitive; empty means no method). All generators reject the
// same set so a proto shared across languages fails at codegen time
// instead of at javac time in generated controller code.
func ValidateHTTPMethod(method string) error {
	if method == "" {
		return nil
	}
	if _, ok := httpMethods[strings.ToUpper(method)]; !ok {
		return fmt.Errorf("invalid HTTP method %q: must be one of GET, POST, PUT, DELETE, PATCH, HEAD, OPTIONS, TRACE", method)
	}
	return nil
}

// ValidateContext rejects context values that cannot be a literal path
// prefix. A raw '#' starts the URL fragment, which HTTP clients never
// send, so the resulting route could never match; '?' would start the
// query string in the middle of the joined URL and swallow the path;
// braces are not valid URI characters in a literal segment; and an
// empty segment ("//") after normalization produces a path prefix no
// router matches (mirroring the SegmentGroup rejection for path
// templates). Literal '#' must be percent-encoded as %23.
func ValidateContext(context string) error {
	if strings.Contains(context, "#") {
		return fmt.Errorf("fragment '#' is not allowed in context %q: encode a literal '#' as %%23", context)
	}
	if strings.Contains(context, "?") {
		return fmt.Errorf("'?' is not allowed in context %q: a query string in the context would swallow the path", context)
	}
	if strings.ContainsAny(context, "{}") {
		return fmt.Errorf("placeholder braces are not allowed in context %q: context is a literal prefix", context)
	}
	// A backslash is read as '/' by WHATWG URL parsers (fetch) and
	// normalized to '/' by servlet containers, so a route declared
	// with one (/a\b) can never match the requested URL (/a/b).
	// Encode a literal backslash as %5C.
	if strings.Contains(context, "\\") {
		return fmt.Errorf("backslash is not allowed in context %q: encode a literal '\\' as %%5C", context)
	}
	for i := 0; i < len(context); i++ {
		if context[i] < 0x20 || context[i] == 0x7f {
			return fmt.Errorf("control character in context %q", context)
		}
	}
	// A '%' that is not a two-hex-digit escape is malformed URL text:
	// the Java runtime's URI.create rejects the joined URL while TS
	// fetch and Go pass it through raw. Reject it here like the path
	// template check; encode a literal '%' as %25.
	for i := 0; i < len(context); i++ {
		if context[i] == '%' && (i+2 >= len(context) || !isHexDigit(context[i+1]) || !isHexDigit(context[i+2])) {
			return fmt.Errorf("invalid percent-encoding in context %q: encode a literal '%%' as %%25", context)
		}
	}
	// An absolute URL is a base URL, not a path prefix: the client
	// joins context and path textually, and the Java runtime's
	// isValidContext rejects it too. Call that out directly instead
	// of reporting the scheme's '//' as an empty path segment.
	if strings.Contains(context, "://") {
		return fmt.Errorf("absolute URL is not allowed in context %q: context is a literal path prefix (pass a base URL to the client instead)", context)
	}
	if strings.Contains(Normalize(context), "//") {
		return fmt.Errorf("empty segment '//' is not allowed in context %q: collapse duplicate slashes", context)
	}
	return nil
}

// boundGreater compares two numeric bounds exactly. Comparing through
// float64 rounds adjacent integers above 2^53 (9007199254740993 vs
// ...992) and long decimals (0.10000000000000000001 vs 0.1) to the same
// value, letting a min > max pair through to emit brands that no value
// can satisfy.
func boundGreater(min, max string) bool {
	minTrimmed := strings.TrimSpace(min)
	maxTrimmed := strings.TrimSpace(max)
	if minNum, err1 := strconv.ParseInt(minTrimmed, 10, 64); err1 == nil {
		if maxNum, err2 := strconv.ParseInt(maxTrimmed, 10, 64); err2 == nil {
			return minNum > maxNum
		}
	}
	if minNum, err1 := strconv.ParseUint(minTrimmed, 10, 64); err1 == nil {
		if maxNum, err2 := strconv.ParseUint(maxTrimmed, 10, 64); err2 == nil {
			return minNum > maxNum
		}
	}
	minRat, ok1 := new(big.Rat).SetString(minTrimmed)
	maxRat, ok2 := new(big.Rat).SetString(maxTrimmed)
	if ok1 && ok2 {
		return minRat.Cmp(maxRat) > 0
	}
	minNum, err1 := strconv.ParseFloat(minTrimmed, 64)
	maxNum, err2 := strconv.ParseFloat(maxTrimmed, 64)
	return err1 == nil && err2 == nil && minNum > maxNum
}

func ValidateFieldValidation(field protoreflect.FieldDescriptor, valid *webpb.FieldValidation) error {
	if valid == nil {
		return nil
	}
	// Kind matrix: each generator renders a constraint only for the field
	// kinds its target annotation/tag actually supports (e.g. Java @Size
	// on an Integer field or @Pattern on a List throws at validation
	// time), so a constraint on the wrong kind is rejected here instead
	// of being emitted inconsistently per language.
	singularString := field.Kind() == protoreflect.StringKind && !field.IsList() && !field.IsMap()
	if (hasMinLen(valid) || hasMaxLen(valid)) && !singularString && !IsCollectionField(field) {
		return fmt.Errorf("invalid validation for field %s: min_len/max_len require a string or collection field", field.Name())
	}
	if hasMinLen(valid) && valid.GetMinLen() < 0 {
		return fmt.Errorf("invalid validation for field %s: min_len %d is negative", field.Name(), valid.GetMinLen())
	}
	if hasMaxLen(valid) && valid.GetMaxLen() < 0 {
		return fmt.Errorf("invalid validation for field %s: max_len %d is negative", field.Name(), valid.GetMaxLen())
	}
	// Java's @Size min/max elements are int: a bound above that range
	// renders as a bare literal javac rejects, so reject it here like
	// the pattern counted-repetition range check.
	if hasMinLen(valid) && valid.GetMinLen() > math.MaxInt32 {
		return fmt.Errorf("invalid validation for field %s: min_len %d exceeds the maximum length bound %d", field.Name(), valid.GetMinLen(), int64(math.MaxInt32))
	}
	if hasMaxLen(valid) && valid.GetMaxLen() > math.MaxInt32 {
		return fmt.Errorf("invalid validation for field %s: max_len %d exceeds the maximum length bound %d", field.Name(), valid.GetMaxLen(), int64(math.MaxInt32))
	}
	if (hasPattern(valid) || valid.GetEmail() || valid.GetNotBlank()) && !singularString {
		return fmt.Errorf("invalid validation for field %s: pattern/email/not_blank require a singular string field", field.Name())
	}
	if (hasMin(valid) || hasMax(valid)) && (!isNumericKind(field.Kind()) || field.IsList() || field.IsMap()) {
		return fmt.Errorf("invalid validation for field %s: min/max require a singular numeric field", field.Name())
	}
	if valid.GetValid() {
		validKind := field.Kind() == protoreflect.MessageKind || field.Kind() == protoreflect.GroupKind
		if field.IsMap() {
			valueKind := GetMapValueDescriptor(field).Kind()
			validKind = valueKind == protoreflect.MessageKind || valueKind == protoreflect.GroupKind
		}
		if !validKind {
			return fmt.Errorf("invalid validation for field %s: valid requires a message field", field.Name())
		}
	}
	if !hasPattern(valid) && valid.GetPatternFlags() != "" {
		return fmt.Errorf("invalid validation for field %s: pattern_flags without pattern", field.Name())
	}
	if hasPattern(valid) {
		// Go/RE2 also accepts (?P<name>...) and (?'name'...) named groups,
		// which are a SyntaxError in JavaScript and a PatternSyntaxException
		// in Java; only (?<name>...) is portable across all targets.
		stripped := stripCharClasses(valid.GetPattern())
		if strings.Contains(stripped, "(?P<") || strings.Contains(stripped, "(?P=") || strings.Contains(stripped, "(?'") {
			return fmt.Errorf("invalid validation pattern for field %s: Go-style named group is not portable to Java/JavaScript", field.Name())
		}
		// Bare inline flag directives ((?i), (?im-s)) are a SyntaxError
		// in every JavaScript engine (only the (?i:...) group form
		// exists there), and (?x:...)/(?U:...) modifiers have no JS
		// equivalent at all. Java/RE2 accept both spellings, so the TS
		// generator would emit a regex literal no JS parser can read.
		// Reject them like the named-group forms above; pattern_flags
		// is the portable spelling for global flags.
		if hasUnsupportedInlineFlags(stripped) {
			return fmt.Errorf("invalid validation pattern for field %s: bare inline flags (?i) and modifiers other than i/m/s are not portable to JavaScript, use pattern_flags instead", field.Name())
		}
		if feature := nonPortableRegexpFeature(valid.GetPattern(), valid.GetPatternFlags()); feature != "" {
			return fmt.Errorf("invalid validation pattern for field %s: %s", field.Name(), feature)
		}
	}
	if hasMinLen(valid) && hasMaxLen(valid) && valid.GetMinLen() > valid.GetMaxLen() {
		return fmt.Errorf("invalid validation for field %s: min_len %d > max_len %d", field.Name(), valid.GetMinLen(), valid.GetMaxLen())
	}
	if hasMin(valid) && hasMax(valid) {
		if boundGreater(valid.GetMin(), valid.GetMax()) {
			return fmt.Errorf("invalid validation for field %s: min %s > max %s", field.Name(), valid.GetMin(), valid.GetMax())
		}
	}
	if hasMin(valid) {
		if err := validateNumericBound(field, "min", valid.GetMin()); err != nil {
			return err
		}
	}
	if hasMax(valid) {
		if err := validateNumericBound(field, "max", valid.GetMax()); err != nil {
			return err
		}
	}
	if hasPattern(valid) {
		if _, err := regexp.Compile(valid.GetPattern()); err != nil && !usesUnsupportedRegexpFeature(valid.GetPattern()) {
			return fmt.Errorf("invalid validation pattern for field %s: %w", field.Name(), err)
		}
		if err := validatePatternFlags(valid.GetPatternFlags()); err != nil {
			return fmt.Errorf("invalid validation pattern flags for field %s: %w", field.Name(), err)
		}
	}
	return nil
}
