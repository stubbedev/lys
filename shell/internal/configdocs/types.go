package configdocs

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/jsontype"
)

const typeSectionDepth = 2

// typeSlug is a CamelCase name as a kebab-case anchor.
func typeSlug(name string) string {
	var b strings.Builder
	for i, c := range name {
		if c < unicode.MaxASCII && unicode.IsUpper(c) && i > 0 {
			b.WriteByte('-')
		}
		b.WriteString(strings.ToLower(string(c)))
	}
	return b.String()
}

// collectTypeDefs is the union of every section's
// $defs, the first section (by name) to define a name winning, the
// synthetic wrappers and primitives left out.
func collectTypeDefs(sections []config.DocSection) map[string]config.Schema {
	defs := map[string]config.Schema{}
	for _, sec := range sections {
		for n, def := range sec.Schema.Defs {
			if _, seen := defs[n]; !seen && !syntheticWrapper(n) {
				defs[n] = def
			}
		}
	}
	return defs
}

func syntheticWrapper(name string) bool {
	if strings.HasPrefix(name, "Array_of_") || strings.HasPrefix(name, "Nullable_") || strings.HasPrefix(name, "Map_of_") {
		return true
	}
	switch name {
	case "boolean", "integer", "number", "string", "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64", "float", "double":
		return true
	}
	return false
}

// typesPage is the shared types page.
func typesPage(defs map[string]config.Schema) string {
	var b strings.Builder
	b.WriteString("---\ntitle: Types\noutline: [2, 3]\n---\n\n<div v-pre>\n\n# Types\n\n")
	b.WriteString("Named types referenced across the config. Every field in the [config reference](" + base + ") that shows a type like `Color` or `ClickAction` links here.\n\n")
	names := make([]string, 0, len(defs))
	for n := range defs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		b.WriteString(typeSection(n, defs[n]))
	}
	b.WriteString("\n</div>\n")
	return b.String()
}

func typeSection(name string, def config.Schema) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s {#%s}\n\n", name, typeSlug(name))
	if trimmed := strings.TrimSpace(def.Description); trimmed != "" {
		b.WriteString(rehostHeadings(trimmed, typeSectionDepth))
		b.WriteByte('\n')
	}
	if body, ok := typeBody(def); ok {
		b.WriteString(body)
		return b.String()
	}
	if structuredDescription(def.Description) {
		return b.String()
	}
	b.WriteString("See the schema for valid values.\n\n")
	return b.String()
}

// typeBody is the first renderer that applies.
func typeBody(def config.Schema) (string, bool) {
	if s, ok := anyOfBranches(def); ok {
		return s, true
	}
	return branchBody(def)
}

// branchBody tries every renderer but anyOf.
func branchBody(def config.Schema) (string, bool) {
	for _, render := range []func(config.Schema) (string, bool){oneOfVariants, enumValues, numericRange, stringPattern, objectShape} {
		if s, ok := render(def); ok {
			return s, true
		}
	}
	return "", false
}

func structuredDescription(desc string) bool {
	for _, l := range lines(desc) {
		if isFenceLine(l) {
			return true
		}
		t := strings.TrimLeft(l, " \t")
		if strings.HasPrefix(t, "#") || strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") || strings.HasPrefix(t, "| ") {
			return true
		}
	}
	return false
}

func anyOfBranches(def config.Schema) (string, bool) {
	var b strings.Builder
	for _, branch := range def.AnyOf {
		if text, ok := branchBody(branch); ok {
			b.WriteString(text)
		}
	}
	return b.String(), b.Len() > 0
}

func oneOfVariants(def config.Schema) (string, bool) {
	var b strings.Builder
	b.WriteString("| Value | Meaning |\n|---|---|\n")
	rows := false
	for _, v := range def.OneOf {
		if v.Const == "" {
			continue
		}
		b.WriteString(tableRow("`"+quoted(v.Const)+"`", v.Description))
		rows = true
	}
	if !rows {
		return "", false
	}
	b.WriteByte('\n')
	return b.String(), true
}

func enumValues(def config.Schema) (string, bool) {
	if len(def.Enum) == 0 {
		return "", false
	}
	parts := make([]string, len(def.Enum))
	for i, v := range def.Enum {
		parts[i] = "`" + quoted(v) + "`"
	}
	return "One of: " + strings.Join(parts, ", ") + ".\n\n", true
}

func numericRange(def config.Schema) (string, bool) {
	if def.Type != jsontype.Integer && def.Type != jsontype.Number {
		return "", false
	}
	lo, hi := def.Minimum, def.Maximum
	var block string
	switch {
	case lo != nil && hi != nil:
		block = fmt.Sprintf("Number in `[%s, %s]`.\n\n", config.JSONText(lo), config.JSONText(hi))
	case lo != nil:
		block = fmt.Sprintf("Number `>= %s`.\n\n", config.JSONText(lo))
	case hi != nil:
		block = fmt.Sprintf("Number `<= %s`.\n\n", config.JSONText(hi))
	default:
		block = "Any number.\n\n"
	}
	if def.Format != "" {
		block += fmt.Sprintf("Serialises as `%s`.\n\n", def.Format)
	}
	return block, true
}

func stringPattern(def config.Schema) (string, bool) {
	if def.Type != jsontype.String {
		return "", false
	}
	block := "String"
	if def.Pattern != "" {
		block += " matching `" + def.Pattern + "`"
	}
	return block + ".\n\n", true
}

func objectShape(def config.Schema) (string, bool) {
	if def.Type != jsontype.Object || len(def.Properties) == 0 {
		return "", false
	}
	var b strings.Builder
	b.WriteString("| Field | Description |\n|---|---|\n")
	for _, prop := range def.Properties {
		b.WriteString(tableRow("`"+prop.Name+"`", summaryLine(prop.Description)))
	}
	b.WriteByte('\n')
	return b.String(), true
}

// quoted is s in quotes, unescaped.
func quoted(s string) string { return "\"" + s + "\"" }
