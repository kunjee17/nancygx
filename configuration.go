package nancygx

import (
	"errors"
	"fmt"
	"reflect"
)

var (
	ErrInvalidConfiguration   = errors.New("nancygx: invalid configuration")
	ErrDuplicateConfiguration = errors.New("nancygx: duplicate configuration")
	ErrMissingConfiguration   = errors.New("nancygx: missing configuration")
)

// ConfigurationSource supplies exact type-keyed immutable bindings.
type ConfigurationSource interface{ ConfigurationValue(reflect.Type) Value }

// ConfigurationValidator optionally validates custom configuration at startup.
type ConfigurationValidator interface{ ValidateConfiguration() error }

// ConfigurationOption is constructed by the typed configuration helpers.
type ConfigurationOption struct {
	key               reflect.Type
	value             any
	provider          func() (any, error)
	replace, fallback bool
}
type configurationBinding struct {
	value                          Value
	explicit, userDefault, builtin bool
}
type configurationRegistry map[reflect.Type]configurationBinding

func WithConfig[T any](value T) ConfigurationOption {
	return ConfigurationOption{key: reflect.TypeFor[T](), value: value}
}
func ReplaceConfig[T any](value T) ConfigurationOption {
	o := WithConfig(value)
	o.replace = true
	return o
}
func WithConfigDefault[T any](provider func() (T, error)) ConfigurationOption {
	o := ConfigurationOption{key: reflect.TypeFor[T](), fallback: true}
	if provider != nil {
		o.provider = func() (any, error) { return provider() }
	}
	return o
}
func ReplaceConfigDefault[T any](provider func() (T, error)) ConfigurationOption {
	o := WithConfigDefault(provider)
	o.replace = true
	return o
}
func Config[T any](source ConfigurationSource) (T, error) {
	var zero T
	if configurationNil(source) {
		return zero, ErrMissingConfiguration
	}
	v := source.ConfigurationValue(reflect.TypeFor[T]())
	if !v.Exists() {
		return zero, ErrMissingConfiguration
	}
	result, ok := v.Raw().(T)
	if !ok || configurationNil(result) {
		return zero, ErrInvalidConfiguration
	}
	return result, nil
}
func configurationNil(v any) bool {
	if v == nil {
		return true
	}
	r := reflect.ValueOf(v)
	switch r.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return r.IsNil()
	}
	return false
}
func (n *Nancy) ConfigurationValue(key reflect.Type) Value {
	if n == nil || key == nil {
		return Value{}
	}
	if key == reflect.TypeFor[RoutingConfig]() {
		return ValueOf(n.config)
	}
	return n.configuration[key].value
}
func (c *Context) ConfigurationValue(key reflect.Type) Value {
	if c == nil || key == nil {
		return Value{}
	}
	if c.configuration == nil {
		return builtinConfiguration()[key].value
	}
	return c.configuration.ConfigurationValue(key)
}
func (r configurationRegistry) clone() configurationRegistry {
	s := make(configurationRegistry, len(r))
	for k, v := range r {
		s[k] = v
	}
	return s
}

// Configure validates a new snapshot. Providers are pure startup factories; their
// captured resources and arbitrary custom object internals remain caller-owned.
func (n *Nancy) Configure(options ...ConfigurationOption) (result *Nancy, err error) {
	defer func() {
		if p := recover(); p != nil {
			result = nil
			err = configurationPanic(p)
		}
	}()
	s := n.Clone()
	s.configuration = n.configuration.clone()
	pending := make([]ConfigurationOption, 0, len(options))
	for _, o := range options {
		if err = applyConfigurationOption(s.configuration, o); err != nil {
			return nil, err
		}
		if o.fallback {
			pending = append(pending, o)
		}
	}
	// A replaced provider retains only its final occurrence and declaration slot.
	for i, o := range pending {
		if supersededProvider(pending, i) || s.configuration[o.key].explicit {
			continue
		}
		value, e := o.provider()
		if e != nil {
			return nil, fmt.Errorf("%w: provider: %w", ErrInvalidConfiguration, e)
		}
		b := s.configuration[o.key]
		b.value = Value{}
		if !configurationNil(value) {
			value, e = normalizeConfiguration(value)
			if e != nil {
				return nil, e
			}
			b.value = ValueOf(value)
		}
		s.configuration[o.key] = b
	}
	if v := s.configuration[reflect.TypeFor[RoutingConfig]()].value; v.Exists() {
		b := s.configuration[reflect.TypeFor[RoutingConfig]()]
		s = s.WithRouting(v.Raw().(RoutingConfig))
		s.configuration[reflect.TypeFor[RoutingConfig]()] = b
	}
	return s, nil
}
func configurationPanic(p any) error {
	if e, ok := p.(error); ok {
		return fmt.Errorf("%w: startup panic: %w", ErrInvalidConfiguration, e)
	}
	return fmt.Errorf("%w: startup panic", ErrInvalidConfiguration)
}
func supersededProvider(options []ConfigurationOption, index int) bool {
	for _, o := range options[index+1:] {
		if o.key == options[index].key {
			return true
		}
	}
	return false
}
func applyConfigurationOption(reg configurationRegistry, o ConfigurationOption) error {
	if o.key == nil {
		return ErrInvalidConfiguration
	}
	b, exists := reg[o.key]
	if o.replace && !exists {
		return ErrMissingConfiguration
	}
	if o.fallback {
		if o.provider == nil {
			return ErrInvalidConfiguration
		}
		if o.replace && !b.userDefault && !b.builtin {
			return ErrMissingConfiguration
		}
		if !o.replace && b.userDefault {
			return ErrDuplicateConfiguration
		}
		b.userDefault = true
		reg[o.key] = b
		return nil
	}
	if !o.replace && b.explicit {
		return ErrDuplicateConfiguration
	}
	if configurationNil(o.value) {
		return ErrInvalidConfiguration
	}
	value, err := normalizeConfiguration(o.value)
	if err != nil {
		return err
	}
	b.value = ValueOf(value)
	b.explicit = true
	reg[o.key] = b
	return nil
}
