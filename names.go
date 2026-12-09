// Names in generated Emela code.

package main

import (
	"regexp"
	"strings"
)

// Reserved words of Emela (spec 3.1). None of them can be an identifier.
var reserved = map[string]bool{
	"fn": true, "type": true, "enum": true, "error": true, "const": true, "trait": true, "impl": true,
	"effect": true, "handler": true, "layer": true, "import": true,
	"pub": true, "opaque": true, "suspend": true,
	"if": true, "else": true, "match": true, "where": true, "fail": true, "escape": true, "use": true,
	"with": true, "assert": true, "loop": true,
	"self": true, "Self": true, "as": true,
}

// safeIdent is a field or function name, with `_` appended when it is a reserved word.
func safeIdent(name string) string {
	if reserved[name] {
		return name + "_"
	}
	return name
}

// pascal turns `snake_case`, `SCREAMING_CASE` or `camelCase` into `PascalCase`.
func pascal(name string) string {
	var b strings.Builder
	for _, w := range snakeWords(name) {
		b.WriteString(strings.ToUpper(w[:1]) + strings.ToLower(w[1:]))
	}
	return b.String()
}

// snake turns `PascalCase`, `camelCase` or `SCREAMING_CASE` into `snake_case`.
func snake(name string) string {
	words := snakeWords(name)
	for i, w := range words {
		words[i] = strings.ToLower(w)
	}
	return strings.Join(words, "_")
}

var (
	lowerUpper = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	acronym    = regexp.MustCompile(`([A-Z]+)([A-Z][a-z])`)
)

func snakeWords(name string) []string {
	name = lowerUpper.ReplaceAllString(name, "${1}_${2}")
	name = acronym.ReplaceAllString(name, "${1}_${2}")
	var words []string
	for _, w := range strings.Split(name, "_") {
		if w != "" {
			words = append(words, w)
		}
	}
	return words
}

// moduleName is the module name of a file name (spec 4.1): `menu_v1` becomes `MenuV1`. A digit
// right after `_` is kept as is.
func moduleName(fileBase string) string {
	var b strings.Builder
	for _, w := range strings.Split(fileBase, "_") {
		if w != "" {
			b.WriteString(strings.ToUpper(w[:1]) + w[1:])
		}
	}
	return b.String()
}
