package catalog

import "strings"

// Spec is one row of a product's spec sheet, e.g. "Thread: M8".
type Spec struct {
	Name, Value string
}

// maxSpecs bounds the spec sheet of one product.
const maxSpecs = 30

// ParseSpecs reads a spec sheet written as one "Name: value" line per row. A line without a name or a value is skipped.
func ParseSpecs(text string) []Spec {
	var out []Spec
	for _, line := range strings.Split(text, "\n") {
		name, value, ok := strings.Cut(line, ":")
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || name == "" || value == "" {
			continue
		}
		out = append(out, Spec{Name: name, Value: value})
		if len(out) == maxSpecs {
			break
		}
	}
	return out
}

// cleanSpecs keeps the spec lines a product can show, in the form the owner wrote them, so they read back the same.
func cleanSpecs(text string) string {
	var lines []string
	for _, s := range ParseSpecs(text) {
		lines = append(lines, s.Name+": "+s.Value)
	}
	return strings.Join(lines, "\n")
}
