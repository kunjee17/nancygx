package nancygx

import (
	"encoding"
	"errors"
	"net/http"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

type bindingPolicy struct {
	context          *Context
	options          BindingOptions
	config           BindingConfig
	fields, elements int
}

func bindingExcluded(path string, excludes []string) bool {
	for _, e := range excludes {
		if path == e || strings.HasPrefix(path, e+".") || strings.HasPrefix(path, e+"[]") {
			return true
		}
	}
	return false
}
func bindingValidateExcludes(t reflect.Type, paths []string) error {
	for _, p := range paths {
		if p == "" || strings.HasPrefix(p, ".") || len(p) > 4096 {
			return ErrInvalidBinding
		}
		parts := strings.Split(strings.TrimPrefix(strings.ReplaceAll(p, "[]", ".[]"), "."), ".")
		current := t
		for _, part := range parts {
			for current.Kind() == reflect.Pointer {
				current = current.Elem()
			}
			if part == "[]" {
				if current.Kind() != reflect.Slice && current.Kind() != reflect.Array && current.Kind() != reflect.Map {
					return ErrInvalidBinding
				}
				current = current.Elem()
				continue
			}
			if current.Kind() != reflect.Struct {
				return ErrInvalidBinding
			}
			f, ok := bindingGoField(current, part)
			if !ok || !f.IsExported() {
				return ErrInvalidBinding
			}
			current = f.Type
		}
	}
	return nil
}
func (p *bindingPolicy) apply(old reflect.Value, n *bindingInput, path string, depth int) (reflect.Value, error) {
	if bindingExcluded(path, p.options.Exclude) || (!n.present && !n.whole && len(n.children) == 0) {
		return old, nil
	}
	if depth > p.config.MaxDepth {
		return old, bindingFailure(BindingErrorLimit, "limit", path, ErrBindingLimit)
	}
	if v, handled, e := p.extensionValue(old, n, path, depth); handled {
		return v, e
	}
	if n.present {
		return p.leaf(old, n, path, depth)
	}
	switch old.Kind() {
	case reflect.Pointer:
		r := reflect.New(old.Type().Elem())
		v := reflect.Zero(old.Type().Elem())
		if !old.IsNil() {
			v = old.Elem()
		}
		next, e := p.apply(v, n, path, depth)
		if e != nil {
			return old, e
		}
		r.Elem().Set(next)
		return r, nil
	case reflect.Struct:
		return p.structure(old, n, path, depth)
	case reflect.Map:
		return p.mapValue(old, n, path, depth)
	case reflect.Slice, reflect.Array:
		return p.collection(old, n, path, depth)
	}
	return old, bindingFailure(BindingErrorInput, "path", path, ErrInvalidBinding)
}
func (p *bindingPolicy) mapValue(old reflect.Value, n *bindingInput, path string, depth int) (reflect.Value, error) {
	p.elements += len(n.children)
	if p.elements > p.config.MaxCollectionElements {
		return old, bindingFailure(BindingErrorLimit, "limit", path, ErrBindingLimit)
	}
	if old.Type().Key().Kind() != reflect.String {
		return old, bindingFailure(BindingErrorConfiguration, "unsupported", path, ErrUnsupportedBinding)
	}
	r := reflect.MakeMapWithSize(old.Type(), old.Len()+len(n.children))
	it := old.MapRange()
	for it.Next() {
		if !n.whole || p.options.NoOverwrite || p.protected(old.Type(), path) {
			r.SetMapIndex(it.Key(), it.Value())
		}
	}
	for _, key := range bindingKeys(n) {
		k := reflect.New(old.Type().Key()).Elem()
		k.SetString(key)
		v := old.MapIndex(k)
		if !v.IsValid() {
			v = reflect.Zero(old.Type().Elem())
		}
		next, e := p.apply(v, n.children[key], path+"[]", depth+1)
		if e != nil {
			return old, e
		}
		r.SetMapIndex(k, next)
	}
	return r, nil
}
func (p *bindingPolicy) collection(old reflect.Value, n *bindingInput, path string, depth int) (reflect.Value, error) {
	indices := make([]int, 0, len(n.children))
	for k := range n.children {
		i, e := strconv.Atoi(k)
		if e != nil || i < 0 || i > 1000000 {
			return old, bindingFailure(BindingErrorInput, "path", path, ErrInvalidBinding)
		}
		indices = append(indices, i)
	}
	sort.Ints(indices)
	p.elements += len(indices)
	if p.elements > p.config.MaxCollectionElements {
		return old, bindingFailure(BindingErrorLimit, "limit", path, ErrBindingLimit)
	}
	length := old.Len()
	if n.whole && !p.options.NoOverwrite && !p.protected(old.Type(), path) && old.Kind() == reflect.Slice {
		length = len(indices)
	}
	if len(indices) > length {
		length = len(indices)
	}
	var r reflect.Value
	if old.Kind() == reflect.Array {
		if length > old.Len() {
			return old, bindingFailure(BindingErrorInput, "path", path, ErrInvalidBinding)
		}
		r = reflect.New(old.Type()).Elem()
		r.Set(old)
	} else {
		r = reflect.MakeSlice(old.Type(), length, length)
		reflect.Copy(r, old)
	}
	for rank, index := range indices {
		v, e := p.apply(r.Index(rank), n.children[strconv.Itoa(index)], path+"[]", depth+1)
		if e != nil {
			return old, e
		}
		r.Index(rank).Set(v)
	}
	return r, nil
}
func bindingScalar(raw any, t reflect.Type) (v reflect.Value, err error) {
	defer func() {
		if x := recover(); x != nil {
			if x == http.ErrAbortHandler {
				panic(x)
			}
			cause := error(ErrInvalidBinding)
			if e, ok := x.(error); ok {
				cause = errors.Join(cause, e)
			}
			err = &bindingPanicFault{cause: cause}
		}
	}()
	if t == reflect.TypeFor[UploadedFile]() {
		if fs, ok := raw.([]UploadedFile); ok {
			if len(fs) != 1 {
				return v, ErrMultipleValues
			}
			return reflect.ValueOf(fs[0]), nil
		}
		if f, ok := raw.(UploadedFile); ok {
			return reflect.ValueOf(f), nil
		}
		return v, ErrConversion
	}
	candidate := reflect.New(t)
	if source := reflect.ValueOf(raw); source.IsValid() && source.Type() == t && bindingOpaqueScalar(t) {
		candidate.Elem().Set(source)
		return candidate.Elem(), nil
	}
	if u, ok := candidate.Interface().(encoding.TextUnmarshaler); ok {
		source := reflect.ValueOf(raw)
		if source.Kind() == reflect.Slice {
			if source.Len() != 1 {
				return v, ErrMultipleValues
			}
			source = source.Index(0)
		}
		text, e := primitiveText(source)
		if e != nil {
			return v, e
		}
		if e = u.UnmarshalText([]byte(text)); e == http.ErrAbortHandler {
			panic(e)
		} else if e != nil {
			return v, e
		}
		return candidate.Elem(), nil
	}
	if t.Kind() == reflect.Bool {
		values := reflect.ValueOf(raw)
		if values.Kind() != reflect.Slice {
			values = reflect.ValueOf([]any{raw})
		}
		truth := false
		for i := 0; i < values.Len(); i++ {
			x := values.Index(i)
			if x.Kind() == reflect.Interface {
				x = x.Elem()
			}
			text, e := primitiveText(x)
			if e != nil {
				return v, e
			}
			if strings.EqualFold(text, "on") {
				truth = true
				continue
			}
			b, e := parsePrimitive(text, t)
			if e != nil {
				return v, e
			}
			truth = truth || b.Bool()
		}
		r := reflect.New(t).Elem()
		r.SetBool(truth)
		return r, nil
	}
	return convertValue(reflect.ValueOf(raw), t)
}
func (p *bindingPolicy) leaf(old reflect.Value, n *bindingInput, path string, depth int) (reflect.Value, error) {
	if p.options.NoOverwrite && old.Kind() != reflect.Slice && old.Kind() != reflect.Array && old.Kind() != reflect.Pointer && old.Kind() != reflect.Map && (old.Kind() != reflect.Struct || bindingOpaqueScalar(old.Type())) && !old.IsZero() {
		return old, nil
	}
	if n.value == nil {
		if p.options.NoOverwrite && !old.IsZero() {
			return old, nil
		}
		if p.protected(old.Type(), path) {
			return old, nil
		}
		switch old.Kind() {
		case reflect.Pointer, reflect.Map, reflect.Slice:
			return reflect.Zero(old.Type()), nil
		}
		return p.bad(old, path, ErrNullValue)
	}
	if old.Kind() == reflect.Pointer {
		base := reflect.Zero(old.Type().Elem())
		if !old.IsNil() {
			base = old.Elem()
		}
		v, e := p.apply(base, n, path, depth)
		if e != nil {
			return old, e
		}
		r := reflect.New(old.Type().Elem())
		r.Elem().Set(v)
		return r, nil
	}
	if n.decoded && primitiveKind(old.Kind()) {

		value, e := bindingDecodedScalar(n.value, old.Type())
		if e != nil {
			return p.bad(old, path, e)
		}
		return value, nil
	}
	if old.Kind() == reflect.Slice || old.Kind() == reflect.Array {
		return p.repeated(old, n, path, depth)
	}

	if !primitiveKind(old.Kind()) && !bindingOpaqueScalar(old.Type()) && !reflect.PointerTo(old.Type()).Implements(reflect.TypeFor[encoding.TextUnmarshaler]()) {
		return old, bindingFailure(BindingErrorConfiguration, "unsupported", path, ErrUnsupportedBinding)
	}
	v, e := bindingScalar(n.value, old.Type())
	if e != nil {
		return p.bad(old, path, e)
	}
	if !primitiveKind(v.Kind()) && !bindingOpaqueScalar(v.Type()) {
		return p.converted(old, v, n, path, depth)
	}
	return v, nil
}
func (p *bindingPolicy) bad(old reflect.Value, path string, e error) (reflect.Value, error) {
	kind := bindingErrorKind(e)
	if kind == BindingErrorInput && p.options.IgnoreErrors {
		return old, nil
	}
	code := "conversion"
	switch kind {
	case BindingErrorConfiguration:
		code = "configuration"
	case BindingErrorCanceled:
		code = "canceled"
	case BindingErrorLimit:
		code = "limit"
	case BindingErrorUnsupportedMedia:
		code = "unsupported"
	}
	if kind == BindingErrorInput && errors.Is(e, ErrMultipleValues) {
		code = "multiple"
	}
	if kind == BindingErrorInput && errors.Is(e, ErrNullValue) {
		code = "null"
	}
	return old, bindingFailure(kind, code, path, e)
}

func (p *bindingPolicy) repeated(old reflect.Value, n *bindingInput, path string, depth int) (reflect.Value, error) {
	src := reflect.ValueOf(n.value)
	if src.Kind() == reflect.Slice || src.Kind() == reflect.Array {
		p.elements += src.Len()
		if p.elements > p.config.MaxCollectionElements {
			return old, bindingFailure(BindingErrorLimit, "limit", path, ErrBindingLimit)
		}
		if old.Kind() == reflect.Array && src.Len() > old.Len() {
			return p.bad(old, path, ErrInvalidBinding)
		}
		length := src.Len()
		if (p.options.NoOverwrite || p.protected(old.Type(), path)) && old.Len() > length {
			length = old.Len()
		}
		var r reflect.Value
		if old.Kind() == reflect.Array {
			r = reflect.New(old.Type()).Elem()
			r.Set(old)
		} else {
			r = reflect.MakeSlice(old.Type(), length, length)
			if p.options.NoOverwrite || p.protected(old.Type(), path) {
				reflect.Copy(r, old)
			}
		}
		for i := 0; i < src.Len(); i++ {
			previous := reflect.Zero(old.Type().Elem())
			if i < old.Len() {
				previous = old.Index(i)
			}
			node := bindingNode()
			node.present = true
			node.decoded = n.decoded
			node.value = src.Index(i).Interface()
			v, e := p.apply(previous, node, path+"[]", depth+1)
			if e != nil {
				return old, e
			}
			r.Index(i).Set(v)
		}
		return r, nil
	}

	return p.bad(old, path, ErrConversion)
}

// Shape changes may not erase a descendant guard, even when the incoming
// container is null or empty. This is a conservative overposting boundary.
func (p *bindingPolicy) protected(t reflect.Type, path string) bool {
	for _, e := range p.options.Exclude {
		if e == path || strings.HasPrefix(e, path+".") || strings.HasPrefix(e, path+"[]") {
			return true
		}
	}
	return bindingTagGuard(t, map[reflect.Type]bool{})
}
func bindingTagGuard(t reflect.Type, seen map[reflect.Type]bool) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if seen[t] {
		return false
	}
	seen[t] = true
	switch t.Kind() {
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			if f.Tag.Get("bind") == "-" || bindingTagGuard(f.Type, seen) {
				return true
			}
		}
	case reflect.Slice, reflect.Array, reflect.Map:
		return bindingTagGuard(t.Elem(), seen)
	}
	return false
}

func (p *bindingPolicy) structure(old reflect.Value, n *bindingInput, path string, depth int) (reflect.Value, error) {
	r := reflect.New(old.Type()).Elem()
	r.Set(old)
	for _, key := range bindingKeys(n) {
		f, ok := bindingGoField(old.Type(), key)
		if !ok || !f.IsExported() || f.Tag.Get("bind") == "-" {
			continue
		}
		name := key
		if path != "" {
			name = path + "." + key
		}
		v, e := p.apply(old.FieldByIndex(f.Index), n.children[key], name, depth+1)
		if e != nil {
			return old, e
		}
		r.FieldByIndex(f.Index).Set(v)
	}
	return r, nil
}

func bindingMergeNodes(a, b *bindingInput) (*bindingInput, error) {
	if a.source == b.source {
		return nil, ErrInvalidBinding
	}
	if a.present || b.present {
		if a.source > b.source {
			return a, nil
		}
		return b, nil
	}
	r := bindingNode()
	r.whole = a.whole || b.whole
	r.source = a.source
	if b.source > r.source {
		r.source = b.source
	}
	for key, node := range a.children {
		r.children[key] = node
	}
	for _, key := range bindingKeys(b) {
		node := b.children[key]
		if previous := r.children[key]; previous != nil {
			var err error
			node, err = bindingMergeNodes(previous, node)
			if err != nil {
				return nil, err
			}
		}
		r.children[key] = node
	}
	return r, nil
}

func bindingNormalize(t reflect.Type, n *bindingInput, path string, depth int, cfg BindingConfig) (*bindingInput, error) {
	if depth > cfg.MaxDepth {
		return nil, bindingFailure(BindingErrorLimit, "limit", path, ErrBindingLimit)
	}
	if n.present {
		return n, nil
	}
	t = bindingBase(t)
	if t == nil {
		return nil, bindingFailure(BindingErrorConfiguration, "unsupported", path, ErrUnsupportedBinding)
	}
	if t.Kind() == reflect.Struct {
		return bindingNormalizeStruct(t, n, path, depth, cfg)
	}
	if t.Kind() != reflect.Map && t.Kind() != reflect.Slice && t.Kind() != reflect.Array {
		return n, nil
	}
	r := *n
	r.children = map[string]*bindingInput{}
	for _, key := range bindingKeys(n) {
		child, e := bindingNormalize(t.Elem(), n.children[key], path+"[]", depth+1, cfg)
		if e != nil {
			return nil, e
		}
		r.children[key] = child
	}
	return &r, nil
}
func bindingNormalizeStruct(t reflect.Type, n *bindingInput, path string, depth int, cfg BindingConfig) (*bindingInput, error) {
	normalized := bindingNode()
	normalized.whole = n.whole
	normalized.decoded = n.decoded
	normalized.collection = n.collection
	normalized.source = n.source
	normalized.unknown = n.unknown
	for _, key := range bindingKeys(n) {
		f, ok := bindingGoField(t, key)
		if !ok {
			var err error
			f, ok, err = bindingField(t, key)
			if err != nil {
				return nil, bindingFailure(BindingErrorInput, "path", path, err)
			}
		}
		if !ok || !f.IsExported() || f.Tag.Get("bind") == "-" {
			continue
		}
		node := n.children[key]
		if previous := normalized.children[f.Name]; previous != nil {
			var err error
			node, err = bindingMergeNodes(previous, node)
			if err != nil {
				return nil, bindingFailure(BindingErrorInput, "path", path, err)
			}
		}
		normalized.children[f.Name] = node
	}

	for _, key := range bindingKeys(normalized) {
		f, _ := bindingGoField(t, key)
		name := key
		if path != "" {
			name = path + "." + key
		}
		child, e := bindingNormalize(f.Type, normalized.children[key], name, depth+1, cfg)
		if e != nil {
			return nil, e
		}
		normalized.children[key] = child
	}
	return normalized, nil
}

// A fresh callback receiver establishes ownership, but exported callback results
// still require the same field, shape and NoOverwrite policy as wire models.
func (p *bindingPolicy) converted(old, value reflect.Value, source *bindingInput, path string, depth int) (reflect.Value, error) {
	node := bindingNode()
	if e := bindingExpand(node, nil, value, source.source, p.config, depth); e != nil {
		kind := BindingErrorConfiguration
		code := "unsupported"
		if errors.Is(e, ErrBindingLimit) {
			kind = BindingErrorLimit
			code = "limit"
		}
		return old, bindingFailure(kind, code, path, e)
	}
	bindingMarkDecoded(node)
	node, e := bindingNormalize(old.Type(), node, path, depth, p.config)
	if e != nil {
		return old, e
	}
	count, e := bindingCount(node, p.config.MaxFields-p.fields+1)
	if e != nil {
		return old, bindingFailure(BindingErrorLimit, "limit", path, e)
	}
	p.fields += count - 1
	return p.apply(old, node, path, depth)
}

func bindingDecodedScalar(raw any, t reflect.Type) (reflect.Value, error) {
	source := reflect.ValueOf(raw)
	for source.Kind() == reflect.Pointer {
		if source.IsNil() {
			return reflect.Value{}, ErrNullValue
		}
		source = source.Elem()
	}
	return convertValue(source, t)
}
