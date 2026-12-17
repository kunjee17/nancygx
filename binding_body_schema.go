package nancygx

import (
	"encoding"
	"encoding/json"
	"encoding/xml"
	"reflect"
	"strings"
)

// Preflight prevents invalid model mappings from becoming data-dependent faults.
func bindingBodySchema(t reflect.Type, format string, seen map[reflect.Type]bool) error {
	t = bindingBase(t)
	if t == nil {
		return ErrUnsupportedBinding
	}
	if seen[t] {
		return nil
	}
	seen[t] = true
	pointer := reflect.PointerTo(t)
	if pointer.Implements(reflect.TypeFor[encoding.TextUnmarshaler]()) || format == "json" && pointer.Implements(reflect.TypeFor[json.Unmarshaler]()) || format == "xml" && pointer.Implements(reflect.TypeFor[xml.Unmarshaler]()) {
		return nil
	}
	switch t.Kind() {
	case reflect.Map:
		if format == "xml" {
			return ErrUnsupportedBinding
		}
		return bindingBodySchema(t.Elem(), format, seen)
	case reflect.Slice, reflect.Array:
		return bindingBodySchema(t.Elem(), format, seen)
	case reflect.Struct:
		return bindingBodyStructSchema(t, format, seen)
	default:
		if !primitiveKind(t.Kind()) {
			return ErrUnsupportedBinding
		}
	}
	return nil
}

func bindingBodyStructSchema(t reflect.Type, format string, seen map[reflect.Type]bool) error {
	names := map[string]bool{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() || f.Tag.Get("bind") == "-" {
			continue
		}
		tag := f.Tag.Get(format)
		if tag == "-" {
			continue
		}
		parts := strings.Split(tag, ",")
		name := parts[0]
		if f.Anonymous && name == "" {
			return ErrUnsupportedBinding
		}
		if format == "xml" && f.Name == "XMLName" {
			continue
		}
		if name == "" {
			name = f.Name
		}
		mode := ""
		if format == "xml" {
			var e error
			mode, e = bindingXMLMode(parts[1:])
			if e != nil {
				return e
			}
		} else {
			name = strings.ToLower(name)
		}
		key := mode + ":" + name
		if names[key] {
			return ErrInvalidBinding
		}
		names[key] = true
		if e := bindingBodySchema(f.Type, format, seen); e != nil {
			return e
		}
	}
	return nil
}

// Resolve the supported XML mode independently of serialization-only options.
func bindingXMLMode(options []string) (string, error) {
	mode := ""
	for _, option := range options {
		switch option {
		case "attr", "chardata":
			if mode != "" {
				return "", ErrInvalidBinding
			}
			mode = option
		case "omitempty":
		default:
			return "", ErrUnsupportedBinding
		}
	}
	return mode, nil
}
