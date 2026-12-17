package validationtags

import (
	"reflect"
	"strings"
)

// Never trust namespace text as a public path: map keys and custom names can
// contain arbitrary submitted data. Match structure against exported Go types.
func safePath(t reflect.Type, namespace string) string {
	if len(namespace) > 8192 {
		return ""
	}
	if t.Name() != "" {
		prefix := t.Name() + "."
		if !strings.HasPrefix(namespace, prefix) {
			return ""
		}
		namespace = strings.TrimPrefix(namespace, prefix)
	} else {
		namespace = strings.TrimPrefix(namespace, ".")
	}
	budget := 1024
	path, ok := pathSuffix(t, namespace, &budget)
	if !ok {
		return ""
	}
	return path
}
func pathSuffix(t reflect.Type, s string, budget *int) (string, bool) {
	*budget--
	if *budget < 0 {
		return "", false
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if s == "" {
		return "", true
	}
	switch t.Kind() {
	case reflect.Struct:
		return structSuffix(t, s, budget)
	case reflect.Map:
		return mapSuffix(t.Elem(), s, budget)
	case reflect.Slice, reflect.Array:
		return indexedSuffix(t.Elem(), s, budget)
	}
	return "", false
}
func joinSuffix(head, rest string) string {
	if rest != "" && !strings.HasPrefix(rest, "[") {
		return head + "." + rest
	}
	return head + rest
}
func structSuffix(t reflect.Type, s string, budget *int) (string, bool) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() || f.Tag.Get("validate") == "-" || !strings.HasPrefix(s, f.Name) {
			continue
		}
		tail := s[len(f.Name):]
		if tail != "" && tail[0] != '.' && tail[0] != '[' {
			continue
		}
		rest, ok := pathSuffix(f.Type, strings.TrimPrefix(tail, "."), budget)
		if ok {
			return joinSuffix(f.Name, rest), true
		}
	}
	return "", false
}
func indexedSuffix(elem reflect.Type, s string, budget *int) (string, bool) {
	end := strings.IndexByte(s, ']')
	if !strings.HasPrefix(s, "[") || end < 2 || end > 20 {
		return "", false
	}
	for _, b := range []byte(s[1:end]) {
		if b < '0' || b > '9' {
			return "", false
		}
	}
	rest, ok := pathSuffix(elem, strings.TrimPrefix(s[end+1:], "."), budget)
	if !ok {
		return "", false
	}
	return joinSuffix(s[:end+1], rest), true
}

func mapSuffix(elem reflect.Type, s string, budget *int) (string, bool) {
	if !strings.HasPrefix(s, "[") {
		return "", false
	}
	// Try structural suffixes; do not copy or format any portion of a map key.
	// A bounded parser budget also bounds adversarial ambiguous bracket sequences.
	for end := 1; end < len(s); end++ {
		if s[end] != ']' {
			continue
		}
		tail := strings.TrimPrefix(s[end+1:], ".")
		rest, ok := pathSuffix(elem, tail, budget)
		if ok {
			return joinSuffix("[*]", rest), true
		}
		if *budget < 0 {
			break
		}
	}
	return "", false
}
