package catalog

import (
	"sort"
	"strings"
)

// Option is one product option, e.g. Size: S, M, L.
type Option struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

// ParseOption reads a name and a comma-separated value list; empty or duplicate values are dropped.
func ParseOption(name, values string) (Option, bool) {
	name = strings.TrimSpace(name)
	seen := map[string]bool{}
	var vs []string
	for _, v := range strings.Split(values, ",") {
		v = strings.TrimSpace(v)
		if v != "" && !seen[strings.ToLower(v)] {
			seen[strings.ToLower(v)] = true
			vs = append(vs, v)
		}
	}
	return Option{name, vs}, name != "" && len(vs) > 0
}

// MaxVariants caps combinations so a typo cannot create thousands of rows.
const MaxVariants = 100

// Combinations returns every value combination as option name → value (cartesian product).
// No options gives one empty combination (the product itself is the single variant).
func Combinations(opts []Option) []map[string]string {
	out := []map[string]string{{}}
	for _, o := range opts {
		var next []map[string]string
		for _, base := range out {
			for _, v := range o.Values {
				m := map[string]string{o.Name: v}
				for k, bv := range base {
					m[k] = bv
				}
				next = append(next, m)
				if len(next) >= MaxVariants {
					return next
				}
			}
		}
		out = next
	}
	return out
}

// Label renders a combination in option order, e.g. "M / Red".
func Label(opts []Option, combo map[string]string) string {
	var parts []string
	for _, o := range opts {
		if v := combo[o.Name]; v != "" {
			parts = append(parts, v)
		}
	}
	if len(parts) == 0 {
		keys := make([]string, 0, len(combo))
		for k := range combo {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			parts = append(parts, combo[k])
		}
	}
	return strings.Join(parts, " / ")
}
