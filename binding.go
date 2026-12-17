package nancygx

import (
	"net/http"
	"reflect"
	"strings"
)

// Bind creates a model from present request fields. Failures return the zero value.
func Bind[T any](c *Context, options ...BindingOptions) (T, error) {
	var value T
	if e := BindInto(c, &value, options...); e != nil {
		var zero T
		return zero, e
	}
	return value, nil
}

// BindInto applies request fields transactionally to a caller-owned model.
func BindInto[T any](c *Context, target *T, options ...BindingOptions) error {
	if target == nil || len(options) > 1 {
		return bindingFailure(BindingErrorConfiguration, "configuration", "", ErrInvalidBinding)
	}
	var opts BindingOptions
	if len(options) == 1 {
		opts = options[0]
		opts.Exclude = append([]string(nil), opts.Exclude...)
	}
	t := reflect.TypeFor[T]()
	base, e := bindingTargetType(t, opts)
	if e != nil {
		return e
	}
	if e := bindingActive(c); e != nil {
		return e
	}
	cfg := DefaultBindingConfig()
	if v, e := Config[BindingConfig](c); e == nil {
		cfg = v
	}
	for _, path := range opts.Exclude {
		if strings.Count(strings.ReplaceAll(path, "[]", "."), ".")+1 > cfg.MaxDepth {
			return bindingFailure(BindingErrorConfiguration, "configuration", "", ErrInvalidBinding)
		}
	}
	limit := DefaultRequestConfig().ParameterLimit
	if v, e := Config[RequestConfig](c); e == nil {
		limit = v.ParameterLimit
	}
	if primitiveKind(base.Kind()) && ((c.Request.PostForm != nil || (c.Request.Body != nil && c.Request.Body != http.NoBody)) && strings.HasPrefix(strings.ToLower(c.Request.Header.Get("Content-Type")), "application/x-www-form-urlencoded")) {
		return bindingFailure(BindingErrorConfiguration, "unsupported", "", ErrUnsupportedBinding)
	}
	root, structured, e := bindingBodyInput(c, t, opts, cfg)
	if e != nil {
		return e
	}

	modelBinder := bindingExtension(c, "model", t, "")
	if structured && modelBinder == nil {
		root, e = bindingCheckBody(c, reflect.ValueOf(target).Elem(), root, opts, cfg)
		if e != nil {
			return e
		}
	}
	if e := bindingNonBody(c, t, root, opts, cfg, limit); e != nil {
		return e
	}
	if !structured {
		if e = bindingAddForm(c, t, root, opts, cfg, limit); e != nil {
			return e
		}
	}
	if modelBinder != nil {
		if _, err := bindingCount(root, cfg.MaxFields); err != nil {
			return bindingBodyError(err)
		}
		root, e = bindingModelApply(c, t, root, opts, cfg)
		if e != nil {
			return e
		}
	}
	root, e = bindingNormalize(t, root, "", 0, cfg)
	if e != nil {
		return e
	}
	fieldCount, e := bindingCount(root, cfg.MaxFields)
	if e != nil {
		return bindingFailure(BindingErrorLimit, "limit", "", e)
	}
	policy := bindingPolicy{options: opts, config: cfg, fields: fieldCount, context: c}
	value, e := policy.apply(reflect.ValueOf(target).Elem(), root, "", 0)
	if e != nil {
		return e
	}
	if e = bindingActive(c); e != nil {
		return e
	}
	reflect.ValueOf(target).Elem().Set(value)
	return nil
}

func bindingNonBody(c *Context, t reflect.Type, root *bindingInput, opts BindingOptions, cfg BindingConfig, limit int) error {
	if opts.BodyOnly {
		return nil
	}
	if base := bindingBase(t); base != nil && primitiveKind(base.Kind()) && (c.rawQuery != "" || len(c.Params) > 0 || len(c.RouteValues) > 0) {
		return bindingFailure(BindingErrorConfiguration, "unsupported", "", ErrUnsupportedBinding)
	}
	if int64(len(c.rawQuery)) > cfg.MaxQueryBytes {
		return bindingFailure(BindingErrorLimit, "limit", "", ErrBindingLimit)
	}
	route := Dictionary{}
	for k, v := range c.Params {
		route[k] = v
	}
	for k, v := range c.RouteValues {
		route[k] = v
		parts, e := bindingParts(k)
		if e == nil {
			path, _ := bindingCanonical(t, parts)
			dest := bindingPathType(t, path)
			if v != nil && dest != nil && dest.Kind() == reflect.String {
				if raw, ok := c.Params[k]; ok {
					route[k] = raw
				}
			}
		}
	}
	route, err := bindingNaming(c, t, route, cfg)
	if err != nil {
		return err
	}
	if e := bindingAdd(root, t, route, 1, cfg); e != nil {
		return e
	}
	query, e := bindingParse(c.rawQuery, limit)
	if e != nil {
		return e
	}
	query, e = bindingNaming(c, t, query, cfg)
	if e != nil {
		return e
	}
	if e = bindingAdd(root, t, query, 2, cfg); e != nil {
		return e
	}

	return nil
}

func bindingTargetType(t reflect.Type, opts BindingOptions) (reflect.Type, error) {
	base := bindingBase(t)
	if base == nil {
		return nil, bindingFailure(BindingErrorConfiguration, "unsupported", "", ErrUnsupportedBinding)
	}
	if base.Kind() != reflect.Struct && base.Kind() != reflect.Slice && base.Kind() != reflect.Array && base.Kind() != reflect.Map && !primitiveKind(base.Kind()) {
		return nil, bindingFailure(BindingErrorConfiguration, "unsupported", "", ErrUnsupportedBinding)
	}
	if t.Kind() != reflect.Struct && t.Kind() != reflect.Slice && t.Kind() != reflect.Array && t.Kind() != reflect.Map && t.Kind() != reflect.Pointer && !primitiveKind(t.Kind()) {
		return nil, bindingFailure(BindingErrorConfiguration, "unsupported", "", ErrUnsupportedBinding)
	}
	if e := bindingSchema(t, map[reflect.Type]bool{}); e != nil {
		return nil, bindingFailure(BindingErrorConfiguration, "configuration", "", e)
	}
	if e := bindingValidateExcludes(t, opts.Exclude); e != nil {
		return nil, bindingFailure(BindingErrorConfiguration, "configuration", "", e)
	}

	return base, nil
}

func bindingCheckBody(c *Context, old reflect.Value, root *bindingInput, opts BindingOptions, cfg BindingConfig) (*bindingInput, error) {
	strict := opts
	strict.IgnoreErrors = false
	check := bindingPolicy{options: strict, config: cfg, context: c}
	if _, e := check.apply(old, root, "", 0); e != nil {
		if bindingIgnored(opts, e) {
			return bindingNode(), nil
		}
		return nil, e
	}
	return root, nil
}
func bindingAddForm(c *Context, t reflect.Type, root *bindingInput, opts BindingOptions, cfg BindingConfig, limit int) error {
	form, e := bindingForm(c, cfg, limit)
	if e != nil {
		return e
	}
	form, e = bindingNaming(c, t, form, cfg)
	if e != nil {
		return e
	}
	return bindingAdd(root, t, form, 3, cfg)
}
