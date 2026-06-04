package output

import "strings"

// ParseFieldMask splits a comma-separated field mask into a slice of paths.
// Trims whitespace and drops empty entries. Returns nil for empty input.
//
// Field masks (PRA5) let an agent request only the fields it needs from a
// response, dropping a multi-KB payload to a handful of bytes — context-window
// discipline (P5).
func ParseFieldMask(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var out []string
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// PickFields returns a new map containing only the paths listed in mask.
// Supports dot-separated nested keys (e.g. "remitente.nombre"). If a key
// points to a []any of maps, the sub-mask is applied to each element.
// An empty or nil mask returns obj unchanged (pass-through).
func PickFields(obj map[string]any, mask []string) map[string]any {
	if len(mask) == 0 {
		return obj
	}

	// Group mask entries by their first segment.
	// "remitente.nombre" → groups["remitente"] = ["nombre"]
	// "numeroGuia"       → groups["numeroGuia"] = nil (leaf)
	groups := make(map[string][]string)
	for _, path := range mask {
		parts := strings.SplitN(path, ".", 2)
		key := parts[0]
		if len(parts) == 2 {
			groups[key] = append(groups[key], parts[1])
		} else {
			if _, exists := groups[key]; !exists {
				groups[key] = nil
			}
		}
	}

	result := make(map[string]any, len(groups))
	for key, subMask := range groups {
		val, ok := obj[key]
		if !ok {
			continue
		}
		if subMask == nil {
			result[key] = val
			continue
		}
		switch v := val.(type) {
		case map[string]any:
			result[key] = PickFields(v, subMask)
		case []any:
			filtered := make([]any, 0, len(v))
			for _, elem := range v {
				if m, ok := elem.(map[string]any); ok {
					filtered = append(filtered, PickFields(m, subMask))
				}
			}
			result[key] = filtered
		default:
			result[key] = val
		}
	}
	return result
}
