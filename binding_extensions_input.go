package nancygx

import (
	"encoding/xml"
	"go/token"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

func bindingRawJSON(raw any, t reflect.Type, cfg BindingConfig, depth int) (*bindingInput, error) {
	if depth > cfg.MaxDepth {
		return nil, ErrBindingLimit
	}
	n := bindingNode()
	t = bindingBase(t)
	if raw == nil {
		n.present = true
		return n, nil
	}
	switch v := raw.(type) {
	case map[string]any:
		n.whole = true
		for _, key := range sortedJSONKeys(v) {
			name := key
			childType := reflect.TypeFor[any]()
			if t != nil && t.Kind() == reflect.Struct {
				f, ok, e := bindingJSONField(t, key)
				if e != nil {
					return nil, e
				}
				if ok {
					name = f.Name
					childType = f.Type
				}
			} else if t != nil && t.Kind() == reflect.Map {
				childType = t.Elem()
			}
			if n.children[name] != nil {
				return nil, ErrInvalidBinding
			}
			child, e := bindingRawJSON(v[key], childType, cfg, depth+1)
			if e != nil {
				return nil, e
			}
			n.children[name] = child
		}
	case []any:
		n.whole = true
		n.collection = true
		for i, v := range v {
			childType := reflect.TypeFor[any]()
			if t != nil && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) {
				childType = t.Elem()
			}
			child, e := bindingRawJSON(v, childType, cfg, depth+1)
			if e != nil {
				return nil, e
			}
			n.children[strconv.Itoa(i)] = child
		}
	default:
		n.present = true
		n.value = raw
	}
	return n, nil
}
func bindingSnapshot(n *bindingInput, t reflect.Type) (any, error) {
	if n.present {
		return bindingSnapshotLeaf(n.value, t), nil
	}
	base := bindingBase(t)
	collection := n.collection || (base != nil && (base.Kind() == reflect.Slice || base.Kind() == reflect.Array))
	if collection {
		keys := bindingKeys(n)
		sort.Slice(keys, func(i, j int) bool { a, _ := strconv.Atoi(keys[i]); b, _ := strconv.Atoi(keys[j]); return a < b })
		r := make([]any, 0, len(keys))
		for _, key := range keys {
			v, e := bindingSnapshot(n.children[key], bindingSnapshotElement(base))
			if e != nil {
				return nil, e
			}
			r = append(r, v)
		}
		return r, nil
	}
	d := Dictionary{}
	for _, key := range bindingKeys(n) {
		ct := reflect.TypeFor[any]()
		if base != nil {
			if base.Kind() == reflect.Struct {
				if f, ok := bindingGoField(base, key); ok {
					ct = f.Type
				}
			} else if base.Kind() == reflect.Map {
				ct = base.Elem()
			}
		}
		v, e := bindingSnapshot(n.children[key], ct)
		if e != nil {
			return nil, e
		}
		d[key] = v
	}
	for key, v := range n.unknown {
		if _, exists := d[key]; exists {
			return nil, ErrInvalidBinding
		}
		d[key] = bindingOwned(reflect.ValueOf(v))
		if vs, ok := d[key].([]string); ok && len(vs) == 1 {
			d[key] = vs[0]
		}
	}
	return d, nil
}

// Clone exported mutable model containers; opaque application resources stay borrowed.
func bindingOwned(v reflect.Value) any {
	if !v.IsValid() {
		return nil
	}
	return bindingOwnedValue(v).Interface()
}
func bindingOwnedValue(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Interface:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		r := reflect.New(v.Type()).Elem()
		r.Set(bindingOwnedValue(v.Elem()))
		return r
	case reflect.Slice:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		r := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := 0; i < v.Len(); i++ {
			r.Index(i).Set(bindingOwnedValue(v.Index(i)))
		}
		return r
	case reflect.Map:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		r := reflect.MakeMapWithSize(v.Type(), v.Len())
		it := v.MapRange()
		for it.Next() {
			r.SetMapIndex(it.Key(), bindingOwnedValue(it.Value()))
		}
		return r

	}
	return v
}
func bindingModelApply(c *Context, t reflect.Type, root *bindingInput, opts BindingOptions, cfg BindingConfig) (*bindingInput, error) {
	o := bindingExtension(c, "model", t, "")
	if o == nil {
		return root, nil
	}
	if opts.BodyOnly && !root.present && !root.whole && len(root.children) == 0 && len(root.unknown) == 0 {
		return root, nil
	}
	value, e := bindingSnapshot(root, t)
	if e != nil {
		return nil, bindingBodyError(e)
	}
	values, ok := value.(Dictionary)
	base := bindingBase(t)
	if !ok || (base.Kind() != reflect.Struct && base.Kind() != reflect.Map) {
		values = Dictionary{"$": value}
	}
	var result any
	var present bool
	e = bindingCallback(func() error {
		var err error
		result, present, err = o.model(c.Request.Context(), ModelBindingInput{Method: c.Request.Method, Header: c.Request.Header.Clone(), Values: values, Options: bindingOptionsCopy(opts)})
		return bindingExtensionError(err)
	})
	if e != nil {
		e = bindingBodyError(e)
		if bindingIgnored(opts, e) {
			return bindingNode(), nil
		}
		return nil, e
	}
	n := bindingNode()
	if present {
		if e = bindingExpand(n, nil, reflect.ValueOf(result), 0, cfg, 0); e != nil {
			return nil, bindingBodyError(e)
		}
		bindingMarkDecoded(n)
	}
	return n, nil
}
func bindingIgnored(opts BindingOptions, e error) bool {
	return opts.IgnoreErrors && bindingErrorKind(e) == BindingErrorInput
}
func bindingNaming(c *Context, t reflect.Type, d Dictionary, cfg BindingConfig) (Dictionary, error) {
	var convention *BindingExtensionOption
	for _, o := range bindingExtensions(c) {
		if o.role == "name" {
			copy := o
			convention = &copy
		}
	}
	if convention == nil {
		return d, nil
	}
	out := Dictionary{}
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		parts, e := bindingParts(key)
		if e != nil {
			return nil, bindingBodyError(e)
		}
		if e = bindingNamingBounds(t, key, parts, cfg); e != nil {
			return nil, bindingBodyError(e)
		}
		current := t
		for i, part := range parts {
			base := bindingBase(current)
			if base == nil {
				break
			}
			switch base.Kind() {
			case reflect.Struct:
				f, ok, err := bindingField(base, part)
				if err != nil {
					return nil, bindingBodyError(err)
				}
				if !ok {
					var name string
					err = bindingCallback(func() error { var e error; name, e = convention.naming(c.Request.Context(), part); return e })
					if err != nil {
						return nil, bindingBodyError(err)
					}
					if !token.IsIdentifier(name) {
						return nil, bindingBodyError(ErrInvalidBinding)
					}
					parts[i] = name
					f, ok, err = bindingField(base, name)
					if err != nil {
						return nil, bindingBodyError(err)
					}
				}
				if ok {
					current = f.Type
				} else {
					current = reflect.TypeFor[any]()
				}
			case reflect.Map, reflect.Slice, reflect.Array:
				current = base.Elem()
			}
		}
		name := strings.Join(parts, ".")
		if _, e = bindingParts(name); e != nil || len(parts) > cfg.MaxDepth {
			return nil, bindingBodyError(ErrInvalidBinding)
		}
		if _, ok := out[name]; ok {
			return nil, bindingBodyError(ErrInvalidBinding)
		}
		out[name] = d[key]
	}
	return out, nil
}

// Reject original collection indices and depth before invoking application naming.
func bindingNamingBounds(t reflect.Type, key string, parts []string, cfg BindingConfig) error {
	for start := strings.IndexByte(key, '['); start >= 0; start = strings.IndexByte(key, '[') {
		key = key[start+1:]
		end := strings.IndexByte(key, ']')
		if end < 0 {
			return ErrInvalidBinding
		}
		if e := bindingNamingIndex(key[:end], cfg); e != nil {
			return e
		}
		key = key[end+1:]
	}
	return bindingNamingPathBounds(t, parts, cfg, 0)
}
func bindingNamingIndex(part string, cfg BindingConfig) error {
	i, e := strconv.Atoi(part)
	if e != nil || i < 0 {
		return ErrInvalidBinding
	}
	if i >= cfg.MaxCollectionElements {
		return ErrBindingLimit
	}
	return nil
}
func bindingNamingPathBounds(t reflect.Type, parts []string, cfg BindingConfig, depth int) error {
	if depth+len(parts) > cfg.MaxDepth {
		return ErrBindingLimit
	}
	if len(parts) == 0 {
		return nil
	}
	base := bindingBase(t)
	if base == nil {
		return nil
	}
	switch base.Kind() {
	case reflect.Struct:
		return bindingNamingStructBounds(base, parts, cfg, depth)
	case reflect.Array, reflect.Slice:
		if e := bindingNamingIndex(parts[0], cfg); e != nil {
			return e
		}
		return bindingNamingPathBounds(base.Elem(), parts[1:], cfg, depth+1)
	case reflect.Map:
		return bindingNamingPathBounds(base.Elem(), parts[1:], cfg, depth+1)
	}
	return nil
}
func bindingNamingStructBounds(t reflect.Type, parts []string, cfg BindingConfig, depth int) error {
	f, ok, e := bindingField(t, parts[0])
	if e != nil {
		return e
	}
	if ok {
		return bindingNamingPathBounds(f.Type, parts[1:], cfg, depth+1)
	}
	if i := strings.LastIndexByte(parts[0], '_'); i > 0 {
		if _, e := strconv.Atoi(parts[0][i+1:]); e == nil {
			expanded := append([]string{parts[0][:i], parts[0][i+1:]}, parts[1:]...)
			return bindingNamingPathBounds(t, expanded, cfg, depth)
		}
	}
	return nil
}

func bindingRawXML(x *bindingXMLElement, t reflect.Type, cfg BindingConfig, depth int) (*bindingInput, error) {
	if depth > cfg.MaxDepth {
		return nil, ErrBindingLimit
	}
	base := bindingBase(t)
	n := bindingNode()
	if base == nil || base.Kind() != reflect.Struct || bindingOpaqueScalar(base) {
		n.present = true
		n.value = x.text
		return n, nil
	}
	n.whole = true
	used := map[*bindingXMLElement]bool{}
	for i := 0; i < base.NumField(); i++ {
		f := base.Field(i)
		if !f.IsExported() {
			continue
		}
		child, matches, e := bindingRawXMLField(x, f, cfg, depth)
		if e != nil {
			return nil, e
		}
		if child != nil {
			n.children[f.Name] = child
		}
		for _, match := range matches {
			used[match] = true
		}
	}
	for _, child := range x.children {
		if used[child] {
			continue
		}
		key := child.start.Name.Local
		if n.children[key] != nil {
			return nil, ErrInvalidBinding
		}
		v, e := bindingRawXMLUnknown(child, cfg, depth+1)
		if e != nil {
			return nil, e
		}
		n.children[key] = v
	}
	return n, nil
}
func bindingRawXMLField(x *bindingXMLElement, f reflect.StructField, cfg BindingConfig, depth int) (*bindingInput, []*bindingXMLElement, error) {
	tag := strings.Split(f.Tag.Get("xml"), ",")
	if tag[0] == "-" {
		return nil, nil, nil
	}
	name := tag[0]
	if name == "" {
		name = f.Name
	}
	mode, e := bindingXMLMode(tag[1:])
	if e != nil {
		return nil, nil, e
	}
	if f.Name == "XMLName" && f.Type == reflect.TypeFor[xml.Name]() {
		child := bindingNode()
		child.present = true
		child.value = x.start.Name
		return child, nil, nil
	}
	matches := bindingXMLFieldMatches(x, mode, name)
	if len(matches) == 0 {
		return nil, nil, nil
	}
	used := matches
	if strings.Contains(name, ">") {
		used = bindingXMLMatches(x, []string{strings.Split(name, ">")[0]})
	}
	ft := bindingBase(f.Type)
	if ft.Kind() == reflect.Slice || ft.Kind() == reflect.Array {
		arr, e := bindingRawXMLCollection(matches, ft, cfg, depth)
		return arr, used, e
	}
	if len(matches) > 1 {
		return nil, nil, ErrInvalidBinding
	}
	v, e := bindingRawXML(matches[0], f.Type, cfg, depth+1)
	return v, used, e
}
func bindingRawXMLUnknown(x *bindingXMLElement, cfg BindingConfig, depth int) (*bindingInput, error) {
	if depth > cfg.MaxDepth {
		return nil, ErrBindingLimit
	}
	n := bindingNode()
	if len(x.children) == 0 {
		n.present = true
		n.value = x.text
		return n, nil
	}
	n.whole = true
	for _, child := range x.children {
		key := child.start.Name.Local
		if n.children[key] != nil {
			return nil, ErrInvalidBinding
		}
		v, e := bindingRawXMLUnknown(child, cfg, depth+1)
		if e != nil {
			return nil, e
		}
		n.children[key] = v
	}
	return n, nil
}

func bindingSnapshotElement(t reflect.Type) reflect.Type {
	if t != nil && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) {
		return t.Elem()
	}
	return reflect.TypeFor[any]()
}

func bindingSnapshotLeaf(value any, t reflect.Type) any {
	if files, ok := value.([]UploadedFile); ok && bindingBase(t) == reflect.TypeFor[UploadedFile]() && len(files) == 1 {
		return files[0]
	}
	base := bindingBase(t)
	raw := reflect.ValueOf(value)
	if base != nil && (base.Kind() == reflect.Slice || base.Kind() == reflect.Array) && raw.IsValid() && (raw.Kind() == reflect.Slice || raw.Kind() == reflect.Array) {
		r := make([]any, raw.Len())
		for i := 0; i < raw.Len(); i++ {
			r[i] = bindingOwned(raw.Index(i))
		}
		return r
	}
	if vs, ok := value.([]string); ok {
		if len(vs) == 1 {
			return vs[0]
		}
		return append([]string(nil), vs...)
	}
	return bindingOwned(raw)
}

func bindingUnknownSnapshot(value any, cfg BindingConfig) (any, error) {
	if v, ok := value.([]string); ok {
		if len(v) > cfg.MaxCollectionElements {
			return nil, ErrBindingLimit
		}
		return append([]string(nil), v...), nil
	}
	n := bindingNode()
	if e := bindingExpand(n, nil, reflect.ValueOf(value), 0, cfg, 0); e != nil {
		return nil, e
	}
	if _, e := bindingCount(n, cfg.MaxFields); e != nil {
		return nil, e
	}
	return bindingSnapshot(n, reflect.TypeOf(value))
}

func bindingSnapshotCount(raw any, limit int) (int, error) {
	if limit < 1 {
		return 0, ErrBindingLimit
	}
	v := reflect.ValueOf(raw)
	if !v.IsValid() {
		return 1, nil
	}
	if v.Kind() != reflect.Map && v.Kind() != reflect.Slice && v.Kind() != reflect.Array {
		return 1, nil
	}
	count := 0
	if v.Kind() == reflect.Map {
		it := v.MapRange()
		for it.Next() {
			part, e := bindingSnapshotCount(it.Value().Interface(), limit-count)
			if e != nil {
				return 0, e
			}
			count += part
		}
	} else {
		for i := 0; i < v.Len(); i++ {
			part, e := bindingSnapshotCount(v.Index(i).Interface(), limit-count)
			if e != nil {
				return 0, e
			}
			count += part
		}
	}
	if count == 0 {
		count = 1
	}
	return count, nil
}

// Retain collection element text until the exact collection converter is selected.
func bindingRawXMLCollection(matches []*bindingXMLElement, t reflect.Type, cfg BindingConfig, depth int) (*bindingInput, error) {
	if len(matches) > cfg.MaxCollectionElements {
		return nil, ErrBindingLimit
	}
	arr := bindingNode()
	arr.whole = true
	arr.collection = true
	for j, child := range matches {
		v, e := bindingRawXML(child, t.Elem(), cfg, depth+1)
		if e != nil {
			return nil, e
		}
		arr.children[strconv.Itoa(j)] = v
	}
	return arr, nil
}
