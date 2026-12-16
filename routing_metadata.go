package nancygx

import (
	"fmt"
	"reflect"
	"unicode"
	"unicode/utf8"
)

// RouteMetadata owns immutable type keys. Application objects remain caller-owned.
type RouteMetadata struct{ store *metadataStore }
type metadataStore struct{ values map[reflect.Type]any }

func (m RouteMetadata) Lookup(t reflect.Type) Value {
	if m.store == nil || t == nil {
		return Value{}
	}
	v, ok := m.store.values[t]
	return Value{v, ok}
}

// Metadata retrieves only the exact registered type key.
func Metadata[T any](r Route) (T, bool) {
	var zero T
	v := r.Metadata.Lookup(reflect.TypeFor[T]())
	if !v.Exists() {
		return zero, false
	}
	x, ok := v.Raw().(T)
	return x, ok
}
func metadataError(message string) {
	panic(fmt.Errorf("%w: metadata: %s", ErrInvalidRegistration, message))
}
func metadataName(name string) {
	if len(name) > 256 || !validID(name) {
		metadataError("invalid route name")
	}
}
func Named(name string) RouteOption {
	return RouteOption{func(s *routeOptionState) {
		metadataName(name)
		if s.name != "" {
			metadataError("duplicate name")
		}
		s.name = name
	}}
}
func Description(text string) RouteOption {
	return RouteOption{func(s *routeOptionState) {
		if s.described || len(text) > 8192 || !utf8.ValidString(text) {
			metadataError("invalid or duplicate description")
		}
		for _, r := range text {
			if unicode.IsControl(r) {
				metadataError("description contains control")
			}
		}
		s.description = text
		s.described = true
	}}
}
func nilMetadata(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}
func (m RouteMetadata) adding(t reflect.Type, v any) RouteMetadata {
	if m.Lookup(t).Exists() {
		metadataError("conflicting type " + t.String())
	}
	values := map[reflect.Type]any{}
	if m.store != nil {
		for k, x := range m.store.values {
			values[k] = x
		}
	}
	values[t] = v
	return RouteMetadata{&metadataStore{values}}
}
func WithMetadata[T any](value T) RouteOption {
	return RouteOption{func(s *routeOptionState) {
		if nilMetadata(value) {
			metadataError("nil route value")
		}
		s.metadata = s.metadata.adding(reflect.TypeFor[T](), value)
	}}
}

type MetadataFactory func(Route) (any, error)

// MetadataModule associates named route factories with an existing explicit module.
// Type optionally chooses an exact interface or base type key.
type MetadataModule struct {
	ModuleID string
	Type     reflect.Type
	Routes   map[string]MetadataFactory
}

func (n *Nancy) WithMetadataModule(m MetadataModule) *Nancy {
	found := false
	for _, owner := range n.ownerCatalog() {
		if owner.id != "" && owner.id == m.ModuleID {
			found = true
		}
	}
	if !found {
		metadataError("module ID must already exist: " + m.ModuleID)
	}
	owned := MetadataModule{ModuleID: m.ModuleID, Type: m.Type, Routes: map[string]MetadataFactory{}}
	for name, f := range m.Routes {
		metadataName(name)
		if f == nil {
			metadataError("nil factory for " + name)
		}
		for _, old := range n.providers {
			if old.ModuleID == m.ModuleID && old.Type == m.Type && old.Routes[name] != nil {
				metadataError("duplicate provider for " + name)
			}
		}
		owned.Routes[name] = f
	}
	s := n.Clone()
	s.providers = append(append([]MetadataModule(nil), n.providers...), owned)
	for i := range s.routes {
		s.compileMetadata(&s.routes[i], []MetadataModule{owned})
	}
	s.rebuildRouting()
	return s
}
func metadataFactoryValue(f MetadataFactory, r Route) (value any) {
	defer func() {
		if failure := recover(); failure != nil {
			metadataError(fmt.Sprintf("factory for module %q route %q failed: %v", r.ModuleID, r.Name, failure))
		}
	}()
	value, err := f(r)
	if err != nil {
		metadataError(fmt.Sprintf("factory for module %q route %q: %v", r.ModuleID, r.Name, err))
	}
	return value
}
func (n *Nancy) compileMetadata(r *route, providers []MetadataModule) {
	for _, m := range providers {
		if m.ModuleID != r.ModuleID || r.Name == "" {
			continue
		}
		f := m.Routes[r.Name]
		if f == nil {
			continue
		}
		v := metadataFactoryValue(f, r.Route)
		if nilMetadata(v) {
			continue
		}
		t := m.Type
		if t == nil {
			t = reflect.TypeOf(v)
		}
		if !reflect.TypeOf(v).AssignableTo(t) {
			metadataError("factory result not assignable to " + t.String())
		}
		r.Metadata = r.Metadata.adding(t, v)
	}
}
