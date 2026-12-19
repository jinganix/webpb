package tsgen

import (
	"regexp"
	"strings"
)

var (
	// Blank line after header comment block before imports or exports.
	headerBlankLine = regexp.MustCompile(`(?m)(// https://github.com/jinganix/webpb\n)\n*(import |export )`)
	// Blank line between the provenance comment and imports or exports.
	provenanceBlankLine = regexp.MustCompile(`(?m)(// [^\n]+\.proto\n)\n*(import |export )`)
	// Blank line before static fromAlias.
	topLevelFromAliasBlankLine = regexp.MustCompile(`(?m)(  static create\([^\n]+\n    return [^\n]+;\n  \})\n(  static fromAlias)`)
	nestedFromAliasBlankLine   = regexp.MustCompile(`(?m)(    static create\([^\n]+\n      return [^\n]+;\n    \})\n(    static fromAlias)`)
	// Remove blank line before namespace closing brace.
	namespaceClosingBlankLine = regexp.MustCompile(`(?m)(\n  \}\n)\n+(\})`)
	// Collapse excessive blank lines and trim trailing whitespace.
	multiBlankLine = regexp.MustCompile(`\n{3,}`)
)

func normalizeTsTemplateOutput(content string) string {
	content = normalizeTsInterfaceBlocks(content)
	content = headerBlankLine.ReplaceAllString(content, "$1\n\n$2")
	content = provenanceBlankLine.ReplaceAllString(content, "$1\n\n$2")
	content = topLevelFromAliasBlankLine.ReplaceAllString(content, "$1\n\n$2")
	content = nestedFromAliasBlankLine.ReplaceAllString(content, "$1\n\n$2")
	content = namespaceClosingBlankLine.ReplaceAllString(content, "$1$2")
	content = multiBlankLine.ReplaceAllString(content, "\n\n")
	return strings.TrimRight(content, "\n") + "\n"
}

func normalizeTsInterfaceBlocks(content string) string {
	lines := strings.Split(content, "\n")
	var out []string
	inInterface := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "export interface ") && strings.HasSuffix(trimmed, "{") {
			inInterface = true
			out = append(out, line)
			continue
		}
		if inInterface {
			if trimmed == "" {
				continue
			}
			if trimmed == "}" {
				inInterface = false
				out = append(out, line)
				continue
			}
			out = append(out, line)
			continue
		}
		out = append(out, line)
	}
	result := strings.Join(out, "\n")
	if strings.HasSuffix(content, "\n") && !strings.HasSuffix(result, "\n") {
		result += "\n"
	}
	return result
}
