package nancygx

import (
	"errors"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// bindingInput retains source priority, explicit null, and actual indices. Adapters
// produce these nodes; only the policy layer may apply them to models.
type bindingInput struct {
	unknown        map[string]any
	nodes          int
	value          any
	present, whole bool
	decoded        bool
	collection     bool
	source         int
	children       map[string]*bindingInput
}

func bindingNode() *bindingInput { return &bindingInput{children: map[string]*bindingInput{}} }
func bindingKeys(n *bindingInput) []string {
	keys := make([]string, 0, len(n.children))
	for k := range n.children {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
func bindingField(t reflect.Type, name string) (reflect.StructField, bool, error) {
	var result reflect.StructField
	found := false
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		wire := f.Tag.Get("bind")
		if wire == "-" {
			continue
		}
		if wire == "" {
			wire = f.Name
		}
		if strings.EqualFold(wire, name) {
			if found {
				return result, false, ErrInvalidBinding
			}
			result = f
			found = true
		}
	}
	return result, found, nil
}
func bindingParts(key string) ([]string, error) {
	if len(key) == 0 || len(key) > 4096 || !utf8.ValidString(key) {
		return nil, ErrInvalidBinding
	}
	var parts []string
	var token strings.Builder
	for i := 0; i < len(key); i++ {
		switch key[i] {
		case '.':
			if token.Len() == 0 {
				return nil, ErrInvalidBinding
			}
			parts = append(parts, token.String())
			token.Reset()
		case '[':
			if token.Len() == 0 {
				return nil, ErrInvalidBinding
			}
			parts = append(parts, token.String())
			token.Reset()
			end := strings.IndexByte(key[i+1:], ']')
			if end < 0 {
				return nil, ErrInvalidBinding
			}
			index := key[i+1 : i+1+end]
			if index == "" {
				return nil, ErrInvalidBinding
			}
			for _, c := range index {
				if c < '0' || c > '9' {
					return nil, ErrInvalidBinding
				}
			}
			parts = append(parts, index)
			i += end + 1
			if i+1 < len(key) {
				if key[i+1] != '.' {
					return nil, ErrInvalidBinding
				}
				i++
			}
			if i+1 == len(key) && key[i] == '.' {
				return nil, ErrInvalidBinding
			}
		case ']':
			return nil, ErrInvalidBinding
		default:
			token.WriteByte(key[i])
		}
	}
	if token.Len() > 0 {
		parts = append(parts, token.String())
	} else if strings.HasSuffix(key, ".") {
		return nil, ErrInvalidBinding
	}
	return parts, nil
}

func bindingCanonical(t reflect.Type, parts []string) ([]string, error) {
	if len(parts) == 0 {
		return nil, nil
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	head := parts[0]
	switch t.Kind() {
	case reflect.Struct:
		f, ok, e := bindingField(t, head)
		if e != nil {
			return nil, e
		}
		if !ok {
			if i := strings.LastIndex(head, "_"); i > 0 {
				if _, e := strconv.Atoi(head[i+1:]); e == nil {
					return bindingCanonical(t, append([]string{head[:i], head[i+1:]}, parts[1:]...))
				}
			}
			return nil, nil
		}
		tail, e := bindingCanonical(f.Type, parts[1:])
		if len(parts) > 1 && len(tail) == 0 && e == nil {
			return nil, nil
		}
		return append([]string{f.Name}, tail...), e
	case reflect.Slice, reflect.Array:
		if _, err := strconv.Atoi(head); err != nil && len(parts) == 1 {
			for _, sep := range []string{"[", "_"} {
				if i := strings.LastIndex(head, sep); i > 0 {
					return bindingCanonical(t, []string{strings.TrimSuffix(head[i+len(sep):], "]"), head[:i]})
				}
			}
		}
		i, e := strconv.Atoi(head)
		if e != nil {
			return nil, nil
		}
		if i < 0 || i > 1000000 {
			return nil, ErrInvalidBinding
		}
		tail, e := bindingCanonical(t.Elem(), parts[1:])
		if len(parts) > 1 && len(tail) == 0 && e == nil {
			return nil, nil
		}
		return append([]string{strconv.Itoa(i)}, tail...), e
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			return nil, ErrUnsupportedBinding
		}
		tail, e := bindingCanonical(t.Elem(), parts[1:])
		if len(parts) > 1 && len(tail) == 0 && e == nil {
			return nil, nil
		}
		return append([]string{head}, tail...), e
	}
	return nil, ErrInvalidBinding
}
func bindingInsert(root *bindingInput, path []string, value any, source int) error {
	n := root
	for _, p := range path {
		if n.present {
			if n.source >= source {
				return ErrInvalidBinding
			}
			n.present = false
			n.decoded = false
			n.whole = false
			n.value = nil
		}
		if source > n.source {
			n.decoded = false
			n.source = source
		}
		if n.children[p] == nil {
			n.children[p] = bindingNode()
		}
		n = n.children[p]
	}
	if len(n.children) > 0 {
		for _, child := range n.children {
			if child.source >= source {
				return ErrInvalidBinding
			}
		}
		n.children = map[string]*bindingInput{}
	}
	if n.present && n.source == source {
		return ErrInvalidBinding
	}
	if !n.present || source > n.source {
		n.present = true
		n.decoded = false
		n.whole = false
		n.value = value
		n.source = source
	}
	return nil
}
func bindingAdd(root *bindingInput, t reflect.Type, d Dictionary, source int, cfg BindingConfig) error {
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		parts, e := bindingParts(key)
		if e != nil {
			return bindingFailure(BindingErrorInput, "path", "", e)
		}
		if len(parts) > cfg.MaxDepth {
			return bindingFailure(BindingErrorLimit, "limit", "", ErrBindingLimit)
		}
		base := bindingBase(t)
		if base != nil && (base.Kind() == reflect.Slice || base.Kind() == reflect.Array) && len(parts) == 2 {
			if _, err := strconv.Atoi(parts[0]); err != nil {
				if _, err := strconv.Atoi(parts[1]); err == nil {
					parts[0], parts[1] = parts[1], parts[0]
				}
			}
		}
		path, e := bindingCanonical(t, parts)
		if e != nil {
			return bindingFailure(BindingErrorInput, "path", "", e)
		}
		if len(path) == 0 {
			if root.unknown == nil {
				root.unknown = map[string]any{}
			}
			unknown, e := bindingUnknownSnapshot(d[key], cfg)
			if e != nil {
				return bindingBodyError(e)
			}
			root.unknown[key] = unknown
			continue
		}
		if e = bindingExpand(root, path, reflect.ValueOf(d[key]), source, cfg, 0); e != nil {
			kind := BindingErrorInput
			code := "path"
			if errors.Is(e, ErrBindingLimit) {
				kind = BindingErrorLimit
				code = "limit"
			}
			if errors.Is(e, ErrUnsupportedBinding) {
				kind = BindingErrorConfiguration
				code = "unsupported"
			}
			return bindingFailure(kind, code, strings.Join(path, "."), e)
		}
	}
	return nil
}

func bindingExpand(root *bindingInput, path []string, v reflect.Value, source int, cfg BindingConfig, depth int) error {
	bytes := 0
	for _, part := range path {
		bytes += len(part) + 1
	}
	if bytes > 4097 {
		return ErrInvalidBinding
	}
	root.nodes++
	if root.nodes > cfg.MaxFields*(cfg.MaxDepth+1)*3 {
		return ErrBindingLimit
	}
	if depth > cfg.MaxDepth {
		return ErrBindingLimit
	}
	if !v.IsValid() {
		return bindingInsert(root, path, nil, source)
	}
	walk := 0
	for v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer {
		walk++
		if walk+depth > cfg.MaxDepth {
			return ErrBindingLimit
		}
		if v.IsNil() {
			return bindingInsert(root, path, nil, source)
		}
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.Struct:
		if bindingOpaqueScalar(v.Type()) {
			return bindingInsert(root, path, v.Interface(), source)
		}
		bindingContainer(root, path, source)
		for i := 0; i < v.NumField(); i++ {
			f := v.Type().Field(i)
			if !f.IsExported() || f.Tag.Get("bind") == "-" {
				continue
			}
			if e := bindingExpand(root, append(append([]string(nil), path...), f.Name), v.Field(i), source, cfg, depth+1); e != nil {
				return e
			}
		}
		return nil
	case reflect.Map:
		return bindingExpandMap(root, path, v, source, cfg, depth)
	case reflect.Slice, reflect.Array:
		return bindingExpandCollection(root, path, v, source, cfg, depth)
	}
	return bindingInsert(root, path, v.Interface(), source)
}
func bindingSchema(t reflect.Type, seen map[reflect.Type]bool) error {
	t = bindingBase(t)
	if t == nil {
		return ErrUnsupportedBinding
	}
	if seen[t] {
		return nil
	}
	seen[t] = true
	switch t.Kind() {
	case reflect.Struct:
		names := map[string]bool{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() || f.Tag.Get("bind") == "-" {
				continue
			}
			wire := f.Tag.Get("bind")
			if wire == "" {
				wire = f.Name
			}
			if len(wire) > 4096 || !utf8.ValidString(wire) || strings.ContainsAny(wire, ".[]") {
				return ErrInvalidBinding
			}
			wire = strings.ToLower(wire)
			if names[wire] {
				return ErrInvalidBinding
			}
			names[wire] = true
			if e := bindingSchema(f.Type, seen); e != nil {
				return e
			}
		}
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			return ErrUnsupportedBinding
		}
		return bindingSchema(t.Elem(), seen)
	case reflect.Array, reflect.Slice:
		return bindingSchema(t.Elem(), seen)
	}
	return nil
}
func bindingPathType(t reflect.Type, path []string) reflect.Type {
	for _, part := range path {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		switch t.Kind() {
		case reflect.Struct:
			f, ok := bindingGoField(t, part)
			if !ok {
				return nil
			}
			t = f.Type
		case reflect.Slice, reflect.Array, reflect.Map:
			t = t.Elem()
		default:
			return nil
		}
	}
	return t
}

func bindingContainer(root *bindingInput, path []string, source int) {
	n := root
	for _, part := range path {
		if n.children[part] == nil {
			n.children[part] = bindingNode()
		}
		n = n.children[part]
	}
	n.whole = true
	n.source = source
}

func bindingExpandMap(root *bindingInput, path []string, v reflect.Value, source int, cfg BindingConfig, depth int) error {
	if v.IsNil() {
		return bindingInsert(root, path, nil, source)
	}
	bindingContainer(root, path, source)
	if v.Type().Key().Kind() != reflect.String {
		return ErrUnsupportedBinding
	}
	if v.Len() > cfg.MaxCollectionElements {
		return ErrBindingLimit
	}
	it := v.MapRange()
	for it.Next() {
		if e := bindingExpand(root, append(append([]string(nil), path...), it.Key().String()), it.Value(), source, cfg, depth+1); e != nil {
			return e
		}
	}
	return nil
}

func bindingExpandCollection(root *bindingInput, path []string, v reflect.Value, source int, cfg BindingConfig, depth int) error {
	if v.Kind() == reflect.Slice && v.IsNil() {
		return bindingInsert(root, path, nil, source)
	}
	if v.Len() > cfg.MaxCollectionElements {
		return ErrBindingLimit
	}
	if primitiveKind(v.Type().Elem().Kind()) || v.Type().Elem() == reflect.TypeFor[UploadedFile]() {
		return bindingInsert(root, path, v.Interface(), source)
	}
	bindingContainer(root, path, source)
	for i := 0; i < v.Len(); i++ {
		if e := bindingExpand(root, append(append([]string(nil), path...), strconv.Itoa(i)), v.Index(i), source, cfg, depth+1); e != nil {
			return e
		}
	}
	return nil
}

func bindingCount(n *bindingInput, limit int) (int, error) {
	count := 0
	for _, raw := range n.unknown {
		part, e := bindingSnapshotCount(raw, limit-count)
		if e != nil {
			return 0, e
		}
		count += part
	}

	if n.present {
		count += 1
		v := reflect.ValueOf(n.value)
		if v.IsValid() && (v.Kind() == reflect.Slice || v.Kind() == reflect.Array) {
			count += v.Len() - 1
		}
	} else if n.whole && len(n.children) == 0 {
		count += 1
	}
	for _, key := range bindingKeys(n) {
		part, e := bindingCount(n.children[key], limit-count)
		if e != nil {
			return 0, e
		}
		count += part
		if count > limit {
			return 0, ErrBindingLimit
		}
	}
	if count > limit {
		return 0, ErrBindingLimit
	}
	return count, nil
}

func bindingGoField(t reflect.Type, name string) (reflect.StructField, bool) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Name == name {
			return f, true
		}
	}
	return reflect.StructField{}, false
}
func bindingBase(t reflect.Type) reflect.Type {
	if t == nil {
		return nil
	}
	seen := map[reflect.Type]bool{}
	for t.Kind() == reflect.Pointer {
		if seen[t] {
			return nil
		}
		seen[t] = true
		t = t.Elem()
	}
	return t
}

// Opaque scalar implementations have no exported model paths to apply. Their
// private internals remain caller-owned, as for other application objects.
func bindingOpaqueScalar(t reflect.Type) bool {
	if t.Kind() != reflect.Struct {
		return false
	}
	for i := 0; i < t.NumField(); i++ {
		if t.Field(i).IsExported() {
			return false
		}
	}
	return true
}

// Expanded callback output is already typed, including every scalar descendant.
// Only policy guards, ownership, presence and budgets run on these values.
func bindingMarkDecoded(n *bindingInput) {
	n.decoded = true
	for _, child := range n.children {
		bindingMarkDecoded(child)
	}
}
