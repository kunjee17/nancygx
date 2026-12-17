package nancygx

import (
	"context"
	"errors"
	"reflect"
)

func bindingConverter(c *Context, t reflect.Type) *BindingExtensionOption {
	if c == nil {
		return nil
	}
	for {
		if o := bindingExtension(c, "value", t, ""); o != nil {
			return o
		}
		if t.Kind() != reflect.Pointer {
			return nil
		}
		t = t.Elem()
	}
}
func (p *bindingPolicy) extensionValue(old reflect.Value, n *bindingInput, path string, depth int) (reflect.Value, bool, error) {
	if p.context == nil || n.decoded {
		return old, false, nil
	}
	o := bindingExtension(p.context, "value", old.Type(), "")
	if o == nil {
		return old, false, nil
	}
	base := old
	for base.Kind() == reflect.Pointer && !base.IsNil() {
		base = base.Elem()
	}
	if p.options.NoOverwrite && (primitiveKind(base.Kind()) || bindingOpaqueScalar(base.Type())) && !base.IsZero() {
		return old, true, nil
	}
	input, e := bindingSnapshot(n, old.Type())
	if e != nil {
		return old, true, bindingBodyError(e)
	}
	var value any
	e = bindingCallback(func() error {
		var err error
		value, err = o.value(p.context.Request.Context(), BindingValueInput{Field: path, Value: input})
		return bindingExtensionError(err)
	})
	if e != nil {
		v, err := p.bad(old, path, bindingBodyError(e))
		return v, true, err
	}
	node := bindingNode()
	e = bindingExpand(node, nil, reflect.ValueOf(value), n.source, p.config, depth)
	if e != nil {
		return old, true, bindingBodyError(e)
	}
	bindingMarkDecoded(node)
	*n = *node
	count, e := bindingCount(n, p.config.MaxFields-p.fields+1)
	if e != nil {
		return old, true, bindingBodyError(e)
	}
	p.fields += count - 1
	v, e := p.apply(old, n, path, depth)
	return v, true, e
}
func bindingExtensionError(e error) error {
	if e == nil {
		return nil
	}
	if errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) {
		return e
	}
	if errors.Is(e, ErrInvalidBinding) || errors.Is(e, ErrInvalidConfiguration) {
		return bindingFailure(BindingErrorConfiguration, "configuration", "", e)
	}
	return e
}
func bindingCustomBody(c *Context, t reflect.Type, data []byte, media string, params map[string]string, opts BindingOptions, cfg BindingConfig, o *BindingExtensionOption, format string) (*bindingInput, error) {
	var e error
	if format == "json" {
		_, e = bindingJSONPreflight(c, data, cfg)
	} else if format == "xml" {
		_, e = bindingXMLTree(c, data, cfg)
	}
	if e != nil {
		return nil, e
	}
	copied := make(map[string]string, len(params))
	for k, v := range params {
		copied[k] = v
	}
	var result any
	var present bool
	e = bindingCallback(func() error {
		var err error
		result, present, err = o.body(c.Request.Context(), BodyBindingInput{MediaType: media, Parameters: copied, Body: append([]byte(nil), data...), Options: bindingOptionsCopy(opts)})
		return bindingExtensionError(err)
	})
	if e != nil {
		return nil, e
	}
	n := bindingNode()
	if present {
		if e = bindingExpand(n, nil, reflect.ValueOf(result), 0, cfg, 0); e != nil {
			return nil, e
		}
		bindingMarkDecoded(n)
	}
	return n, nil
}
