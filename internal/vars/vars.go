// Package vars expands build-time ${name} placeholders in configuration values.
package vars

import (
	"fmt"
	"sort"
	"strings"
)

// Expand replaces ${name} placeholders in value using table.
// It returns an error naming field when a placeholder is unresolved.
func Expand(value string, table map[string]string, field string) (string, error) {
	if !strings.Contains(value, "${") {
		return value, nil
	}
	var out strings.Builder
	rest := value
	for {
		start := strings.Index(rest, "${")
		if start < 0 {
			out.WriteString(rest)
			break
		}
		out.WriteString(rest[:start])
		rest = rest[start+2:]
		stop := strings.Index(rest, "}")
		if stop < 0 {
			out.WriteString("${")
			out.WriteString(rest)
			break
		}
		key := rest[:stop]
		replacement, ok := table[key]
		if !ok {
			return "", fmt.Errorf("%s: unresolved variable %q", field, key)
		}
		out.WriteString(replacement)
		rest = rest[stop+1:]
	}
	return out.String(), nil
}

// ExpandSlice expands each element of values.
func ExpandSlice(values []string, table map[string]string, field string) ([]string, error) {
	if len(values) == 0 {
		return values, nil
	}
	out := make([]string, len(values))
	for i, value := range values {
		expanded, err := Expand(value, table, fmt.Sprintf("%s[%d]", field, i))
		if err != nil {
			return nil, err
		}
		out[i] = expanded
	}
	return out, nil
}

// DefaultBeginToken and DefaultEndToken are the default resource placeholder
// delimiters (for example @{{project.name}}).
const (
	DefaultBeginToken = "@{{"
	DefaultEndToken   = "}}"
)

// ReplaceKnown replaces placeholders in input when name exists in table
// (built-in variables plus merged package/profiles variables), using the
// default @{{name}} delimiters. Unknown placeholders are preserved verbatim
// and never cause an error.
func ReplaceKnown(input string, table map[string]string) string {
	return ReplaceKnownDelimited(input, DefaultBeginToken, DefaultEndToken, table)
}

// ReplaceKnownDelimited replaces begin...end placeholders in input when the
// enclosed name exists in table. Unknown placeholders are preserved verbatim
// and never cause an error. Empty delimiters fall back to the default tokens.
func ReplaceKnownDelimited(input, begin, end string, table map[string]string) string {
	if len(table) == 0 {
		return input
	}
	if begin == "" {
		begin = DefaultBeginToken
	}
	if end == "" {
		end = DefaultEndToken
	}
	return replaceDelimited(input, begin, end, func(key string) (string, bool) {
		value, ok := table[key]
		return value, ok
	})
}

// Resolve recursively expands ${name} references found inside variable values
// (for example a custom variable defined as "${profile.name}"). References to
// other built-in or custom variables use the already-merged table, so custom
// variables override built-in values before resolution. Undefined references
// and cyclic references are preserved verbatim. The input map is not mutated.
func Resolve(table map[string]string) map[string]string {
	if len(table) == 0 {
		return table
	}
	needsResolve := false
	for _, value := range table {
		if strings.Contains(value, "${") {
			needsResolve = true
			break
		}
	}
	if !needsResolve {
		return table
	}
	cyclic := cyclicVariables(table)
	out := make(map[string]string, len(table))
	var resolve func(name string, depth int) string
	resolve = func(name string, depth int) string {
		if value, ok := out[name]; ok {
			return value
		}
		raw, ok := table[name]
		if !ok || depth > maxResolveDepth {
			return "${" + name + "}"
		}
		if cyclic[name] {
			// Variables on a reference cycle are preserved verbatim.
			out[name] = raw
			return raw
		}
		value := resolveRefs(raw, func(key string) (string, bool) {
			if _, exists := table[key]; !exists {
				return "", false
			}
			if cyclic[key] {
				// Keep a reference to a cyclic variable untouched rather than
				// inlining its (unresolved) value, so Resolve stays idempotent.
				return "${" + key + "}", true
			}
			return resolve(key, depth+1), true
		})
		out[name] = value
		return value
	}
	for name := range table {
		resolve(name, 0)
	}
	return out
}

// cyclicVariables finds all variables that take part in a direct or multi-step
// reference cycle using DFS with a recursion stack.
func cyclicVariables(table map[string]string) map[string]bool {
	const (
		unvisited = iota
		visiting
		done
	)
	state := make(map[string]int, len(table))
	cyclic := map[string]bool{}
	var stack []string
	var visit func(name string)
	visit = func(name string) {
		state[name] = visiting
		stack = append(stack, name)
		forEachRef(table[name], func(key string) {
			if _, exists := table[key]; !exists {
				return
			}
			switch state[key] {
			case unvisited:
				visit(key)
			case visiting:
				for i := len(stack) - 1; i >= 0; i-- {
					cyclic[stack[i]] = true
					if stack[i] == key {
						break
					}
				}
			}
		})
		stack = stack[:len(stack)-1]
		state[name] = done
	}
	for name := range table {
		if state[name] == unvisited {
			visit(name)
		}
	}
	return cyclic
}

func forEachRef(input string, fn func(string)) {
	rest := input
	for {
		start := strings.Index(rest, "${")
		if start < 0 {
			return
		}
		rest = rest[start+2:]
		stop := strings.Index(rest, "}")
		if stop < 0 {
			return
		}
		if key := rest[:stop]; key != "" {
			fn(key)
		}
		rest = rest[stop+1:]
	}
}

// maxResolveDepth limits nested variable resolution so an unexpectedly deep
// reference chain cannot exhaust the stack.
const maxResolveDepth = 256

// resolveRefs replaces ${name} placeholders using lookup. When lookup reports
// false, the placeholder is preserved verbatim. Placeholders are processed in
// a single pass; replacement values are not scanned again.
func resolveRefs(input string, lookup func(string) (string, bool)) string {
	return replaceDelimited(input, "${", "}", lookup)
}

// replaceDelimited scans input for begin<key>end placeholders in a single pass
// and replaces each key using lookup. Unresolved and unclosed placeholders are
// preserved verbatim; replacement values are not scanned again.
func replaceDelimited(input, begin, end string, lookup func(string) (string, bool)) string {
	if begin == "" || end == "" || !strings.Contains(input, begin) {
		return input
	}
	var out strings.Builder
	out.Grow(len(input))
	rest := input
	for {
		start := strings.Index(rest, begin)
		if start < 0 {
			out.WriteString(rest)
			break
		}
		out.WriteString(rest[:start])
		rest = rest[start+len(begin):]
		stop := strings.Index(rest, end)
		if stop < 0 {
			out.WriteString(begin)
			out.WriteString(rest)
			break
		}
		key := rest[:stop]
		if value, ok := lookup(key); ok {
			out.WriteString(value)
		} else {
			out.WriteString(begin)
			out.WriteString(key)
			out.WriteString(end)
		}
		rest = rest[stop+len(end):]
	}
	return out.String()
}

// ExpandMapValues expands each value of values, preserving keys.
func ExpandMapValues(values map[string]string, table map[string]string, field string) (map[string]string, error) {
	if len(values) == 0 {
		return values, nil
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make(map[string]string, len(values))
	for _, key := range keys {
		expanded, err := Expand(values[key], table, fmt.Sprintf("%s[%q]", field, key))
		if err != nil {
			return nil, err
		}
		out[key] = expanded
	}
	return out, nil
}
