package nancygx

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"reflect"
	"strings"
)

// BindingResult is a whole typed candidate. Present distinguishes no input from zeros.
type BindingResult[T any] struct {
	Value   T
	Present bool
}

// ModelBindingInput contains owned request metadata and canonical incoming fields.
type ModelBindingInput struct {
	Method  string
	Header  http.Header
	Values  Dictionary
	Options BindingOptions
}

// BodyBindingInput contains bounded copied bytes, never the host request reader.
type BodyBindingInput struct {
	MediaType  string
	Parameters map[string]string
	Body       []byte
	Options    BindingOptions
}

// BindingValueInput identifies a canonical field and its owned incoming value.
type BindingValueInput struct {
	Field string
	Value any
}

// BodyDeserializerConfig bounds custom media independently of format category limits.
type BodyDeserializerConfig struct {
	MaxBodyBytes int64
	MaxDepth     int
}

// BindingExtensionOption declares a named, exactly keyed binding extension.
type BindingExtensionOption struct {
	role, name, media string
	key               reflect.Type
	replace           bool
	limits            BodyDeserializerConfig
	model             func(context.Context, ModelBindingInput) (any, bool, error)
	body              func(context.Context, BodyBindingInput) (any, bool, error)
	value             func(context.Context, BindingValueInput) (any, error)
	naming            func(context.Context, string) (string, error)
}

func WithModelBinder[T any](name string, f func(context.Context, ModelBindingInput) (BindingResult[T], error)) BindingExtensionOption {
	o := BindingExtensionOption{role: "model", name: name, key: reflect.TypeFor[T]()}
	if f != nil {
		o.model = func(c context.Context, in ModelBindingInput) (any, bool, error) {
			r, e := f(c, in)
			return r.Value, r.Present, e
		}
	}
	return o
}
func ReplaceModelBinder[T any](name string, f func(context.Context, ModelBindingInput) (BindingResult[T], error)) BindingExtensionOption {
	o := WithModelBinder(name, f)
	o.replace = true
	return o
}
func WithBodyDeserializer[T any](name, media string, limits BodyDeserializerConfig, f func(context.Context, BodyBindingInput) (BindingResult[T], error)) BindingExtensionOption {
	o := BindingExtensionOption{role: "body", name: name, media: media, key: reflect.TypeFor[T](), limits: limits}
	if f != nil {
		o.body = func(c context.Context, in BodyBindingInput) (any, bool, error) {
			r, e := f(c, in)
			return r.Value, r.Present, e
		}
	}
	return o
}
func ReplaceBodyDeserializer[T any](name, media string, limits BodyDeserializerConfig, f func(context.Context, BodyBindingInput) (BindingResult[T], error)) BindingExtensionOption {
	o := WithBodyDeserializer(name, media, limits, f)
	o.replace = true
	return o
}
func WithBindingConverter[T any](name string, f func(context.Context, BindingValueInput) (T, error)) BindingExtensionOption {
	o := BindingExtensionOption{role: "value", name: name, key: reflect.TypeFor[T]()}
	if f != nil {
		o.value = func(c context.Context, in BindingValueInput) (any, error) { return f(c, in) }
	}
	return o
}
func ReplaceBindingConverter[T any](name string, f func(context.Context, BindingValueInput) (T, error)) BindingExtensionOption {
	o := WithBindingConverter(name, f)
	o.replace = true
	return o
}
func WithFieldNameConverter(name string, f func(context.Context, string) (string, error)) BindingExtensionOption {
	return BindingExtensionOption{role: "name", name: name, naming: f}
}
func ReplaceFieldNameConverter(name string, f func(context.Context, string) (string, error)) BindingExtensionOption {
	o := WithFieldNameConverter(name, f)
	o.replace = true
	return o
}
func extensionInvalid() error { return errors.Join(ErrInvalidConfiguration, ErrInvalidBinding) }
func (o *BindingExtensionOption) validate() error {
	if o.name == "" || strings.TrimSpace(o.name) != o.name {
		return extensionInvalid()
	}
	if o.role == "name" {
		if o.naming == nil {
			return extensionInvalid()
		}
		return nil
	}
	if o.key == nil || (o.model == nil && o.body == nil && o.value == nil) {
		return extensionInvalid()
	}
	if _, e := bindingTargetType(o.key, BindingOptions{}); e != nil {
		return errors.Join(extensionInvalid(), e)
	}
	if o.role != "body" {
		return nil
	}
	media, params, e := mime.ParseMediaType(o.media)
	if e != nil || len(params) != 0 || strings.Contains(media, "*") || !strings.Contains(media, "/") || media == "application/x-www-form-urlencoded" || media == "multipart/form-data" {
		return extensionInvalid()
	}
	o.media = strings.ToLower(media)
	if o.limits.MaxBodyBytes == 0 {
		o.limits.MaxBodyBytes = 1048576
	}
	if o.limits.MaxDepth == 0 {
		o.limits.MaxDepth = 64
	}
	if o.limits.MaxBodyBytes < 0 || o.limits.MaxBodyBytes > 1073741824 || o.limits.MaxDepth < 0 || o.limits.MaxDepth > 256 {
		return extensionInvalid()
	}
	return nil
}
func extensionSame(a, b BindingExtensionOption) bool {
	return a.role == b.role && a.key == b.key && a.media == b.media
}
func extensionRegister(options []BindingExtensionOption, o BindingExtensionOption) ([]BindingExtensionOption, error) {
	index := -1
	for i, old := range options {
		if old.role == o.role && (old.name == o.name || extensionSame(old, o)) {
			if old.name != o.name || !extensionSame(old, o) {
				return nil, extensionInvalid()
			}
			index = i
		}
	}
	if (index >= 0) != o.replace {
		return nil, extensionInvalid()
	}
	o.replace = false
	out := append([]BindingExtensionOption(nil), options...)
	if index >= 0 {
		out[index] = o
	} else {
		out = append(out, o)
	}
	return out, nil
}

// ConfigureBinding returns an independent immutable extension registry snapshot.
func (n *Nancy) ConfigureBinding(options ...BindingExtensionOption) (*Nancy, error) {
	s := n.Clone()
	for _, o := range options {
		if e := o.validate(); e != nil {
			return nil, e
		}
		var e error
		s.bindingExtensions, e = extensionRegister(s.bindingExtensions, o)
		if e != nil {
			return nil, e
		}
	}
	return s, nil
}
func bindingExtensions(c *Context) []BindingExtensionOption {
	if n, ok := c.configuration.(*Nancy); ok {
		return n.bindingExtensions
	}
	return nil
}
func bindingExtension(c *Context, role string, t reflect.Type, media string) *BindingExtensionOption {
	for _, o := range bindingExtensions(c) {
		if o.role == role && o.key == t && o.media == media {
			return &o
		}
	}
	return nil
}
func bindingOptionsCopy(o BindingOptions) BindingOptions {
	o.Exclude = append([]string(nil), o.Exclude...)
	return o
}
