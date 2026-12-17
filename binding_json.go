package nancygx

import (
	"bytes"
	"encoding"
	"encoding/json"
	"io"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

type bindingJSONParser struct {
	c                *Context
	d                *json.Decoder
	cfg              BindingConfig
	fields, elements int
}

func bindingJSON(c *Context, data []byte, t reflect.Type, opts BindingOptions, cfg BindingConfig) (*bindingInput, error) {
	raw, e := bindingJSONPreflight(c, data, cfg)
	if e != nil {
		return nil, e
	}
	if bindingExtension(c, "model", t, "") != nil {
		return bindingRawJSON(raw, t, cfg, 0)
	}
	return bindingJSONModelContext(c, raw, t, "", opts, cfg, false)
}
func bindingJSONPreflight(c *Context, data []byte, cfg BindingConfig) (any, error) {
	if !utf8.Valid(data) {
		return nil, ErrInvalidBinding
	}
	p := bindingJSONParser{c: c, d: json.NewDecoder(bytes.NewReader(data)), cfg: cfg}
	p.d.UseNumber()
	raw, e := p.read(0)
	if e != nil {
		return nil, e
	}
	if _, e = p.d.Token(); e != io.EOF {
		return nil, ErrInvalidBinding
	}
	return raw, nil
}
func (p *bindingJSONParser) read(depth int) (any, error) {
	if e := bindingActive(p.c); e != nil {
		return nil, e
	}
	if depth > p.cfg.MaxDepth {
		return nil, bindingFailure(BindingErrorLimit, "limit", "", ErrBindingLimit)
	}
	tok, e := p.d.Token()
	if e != nil {
		return nil, e
	}
	d, ok := tok.(json.Delim)
	if !ok {
		return tok, nil
	}
	switch d {
	case '{':
		obj := map[string]any{}
		for p.d.More() {
			k, e := p.d.Token()
			if e != nil {
				return nil, e
			}
			key, ok := k.(string)
			if !ok {
				return nil, ErrInvalidBinding
			}
			if _, ok = obj[key]; ok {
				return nil, ErrInvalidBinding
			}
			p.fields++
			if p.fields > p.cfg.MaxFields {
				return nil, bindingFailure(BindingErrorLimit, "limit", "", ErrBindingLimit)
			}
			v, e := p.read(depth + 1)
			if e != nil {
				return nil, e
			}
			obj[key] = v
		}
		_, e = p.d.Token()
		return obj, e
	case '[':
		arr := []any{}
		for p.d.More() {
			p.elements++
			if p.elements > p.cfg.MaxCollectionElements {
				return nil, bindingFailure(BindingErrorLimit, "limit", "", ErrBindingLimit)
			}
			v, e := p.read(depth + 1)
			if e != nil {
				return nil, e
			}
			arr = append(arr, v)
		}
		_, e = p.d.Token()
		return arr, e
	}
	return nil, ErrInvalidBinding
}
func bindingJSONModel(raw any, t reflect.Type, path string, opts BindingOptions, cfg BindingConfig, quoted bool) (*bindingInput, error) {
	return bindingJSONModelContext(nil, raw, t, path, opts, cfg, quoted)
}
func bindingJSONModelContext(c *Context, raw any, t reflect.Type, path string, opts BindingOptions, cfg BindingConfig, quoted bool) (*bindingInput, error) {
	n := bindingNode()
	if bindingExcluded(path, opts.Exclude) {
		return n, nil
	}
	if raw == nil {
		n.present = true
		return n, nil
	}
	if c != nil && bindingConverter(c, t) != nil {
		return bindingRawJSON(raw, t, cfg, 0)
	}
	base := bindingBase(t)
	if base == nil {
		return nil, ErrUnsupportedBinding
	}
	custom := reflect.PointerTo(base).Implements(reflect.TypeFor[json.Unmarshaler]()) || reflect.PointerTo(base).Implements(reflect.TypeFor[encoding.TextUnmarshaler]())
	if custom || primitiveKind(base.Kind()) || (base.Kind() == reflect.Slice && base.Elem().Kind() == reflect.Uint8) {
		return bindingJSONScalar(raw, t, base, cfg, quoted, custom)
	}
	switch base.Kind() {
	case reflect.Struct:
		return bindingJSONObject(c, raw, base, path, opts, cfg)
	case reflect.Map:
		return bindingJSONMap(c, raw, base, path, opts, cfg)
	case reflect.Slice, reflect.Array:
		return bindingJSONArray(c, raw, base, path, opts, cfg)
	default:
		return nil, bindingFailure(BindingErrorConfiguration, "unsupported", path, ErrUnsupportedBinding)
	}
}
func sortedJSONKeys(m map[string]any) []string {
	n := bindingNode()
	for k := range m {
		n.children[k] = nil
	}
	return bindingKeys(n)
}

func bindingJSONObject(c *Context, raw any, base reflect.Type, path string, opts BindingOptions, cfg BindingConfig) (*bindingInput, error) {
	n := bindingNode()
	n.whole = true
	obj, ok := raw.(map[string]any)
	if !ok {
		return nil, ErrConversion
	}
	seen := map[string]bool{}
	for _, key := range sortedJSONKeys(obj) {
		f, found, err := bindingJSONField(base, key)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		if seen[f.Name] {
			return nil, ErrInvalidBinding
		}
		seen[f.Name] = true
		if f.Tag.Get("bind") == "-" {
			continue
		}
		childPath := f.Name
		if path != "" {
			childPath = path + "." + f.Name
		}
		q := false
		for _, part := range strings.Split(f.Tag.Get("json"), ",")[1:] {
			if part == "string" {
				q = true
			}
		}
		child, e := bindingJSONModelContext(c, obj[key], f.Type, childPath, opts, cfg, q)
		if e != nil {
			return nil, e
		}
		n.children[f.Name] = child
	}

	return n, nil
}
func bindingJSONField(base reflect.Type, key string) (reflect.StructField, bool, error) {
	var result reflect.StructField
	found := false
	for i := 0; i < base.NumField(); i++ {
		x := base.Field(i)
		if !x.IsExported() {
			continue
		}
		name := strings.Split(x.Tag.Get("json"), ",")[0]
		if name == "-" {
			continue
		}
		if name == "" {
			name = x.Name
		}
		if strings.EqualFold(key, name) {
			if found {
				return result, false, bindingFailure(BindingErrorConfiguration, "configuration", "", ErrInvalidBinding)
			}
			result = x
			found = true
		}
	}
	return result, found, nil
}

func bindingJSONScalar(raw any, t, base reflect.Type, cfg BindingConfig, quoted, custom bool) (*bindingInput, error) {
	n := bindingNode()
	data, e := json.Marshal(raw)
	if e != nil {
		return nil, e
	}
	if quoted {
		s, ok := raw.(string)
		if !ok {
			return nil, ErrConversion
		}
		data = []byte(s)
	}
	v := reflect.New(t)
	e = bindingCallback(func() error { return json.Unmarshal(data, v.Interface()) })
	if e != nil {
		return nil, e
	}
	if custom && !bindingOpaqueScalar(base) {
		if e = bindingExpand(n, nil, v.Elem(), 0, cfg, 0); e != nil {
			return nil, e
		}
		bindingMarkDecoded(n)
		return n, nil
	}
	n.present = true
	n.decoded = true
	n.value = v.Elem().Interface()
	return n, nil
}

func bindingJSONMap(c *Context, raw any, base reflect.Type, path string, opts BindingOptions, cfg BindingConfig) (*bindingInput, error) {
	n := bindingNode()
	obj, ok := raw.(map[string]any)
	if !ok || base.Key().Kind() != reflect.String {
		return nil, ErrConversion
	}
	n.whole = true
	for _, k := range sortedJSONKeys(obj) {
		child, e := bindingJSONModelContext(c, obj[k], base.Elem(), path+"[]", opts, cfg, false)
		if e != nil {
			return nil, e
		}
		n.children[k] = child
	}

	return n, nil
}

func bindingJSONArray(c *Context, raw any, base reflect.Type, path string, opts BindingOptions, cfg BindingConfig) (*bindingInput, error) {
	n := bindingNode()
	arr, ok := raw.([]any)
	if !ok {
		return nil, ErrConversion
	}
	n.whole = true
	for i, v := range arr {
		child, e := bindingJSONModelContext(c, v, base.Elem(), path+"[]", opts, cfg, false)
		if e != nil {
			return nil, e
		}
		n.children[strconv.Itoa(i)] = child
	}

	return n, nil
}
