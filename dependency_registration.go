package nancygx

import (
	"context"
	"errors"
	"fmt"
	"reflect"
)

type Lifetime uint8

const (
	Singleton Lifetime = iota
	PerRequest
	Transient
)

var (
	ErrMissingDependency    = errors.New("nancygx: missing dependency")
	ErrInvalidDependency    = errors.New("nancygx: invalid dependency")
	ErrDependencyCycle      = errors.New("nancygx: dependency cycle")
	ErrUndeclaredDependency = errors.New("nancygx: undeclared dependency")
	ErrDependencyScope      = errors.New("nancygx: invalid dependency scope")
)

type DependencyOption struct {
	key      reflect.Type
	lifetime Lifetime
	factory  func(*Scope) (any, error)
	deps     []reflect.Type
	replace  bool
}

func WithDependency[T any](l Lifetime, f func(*Scope) (T, error), deps ...reflect.Type) DependencyOption {
	o := DependencyOption{key: reflect.TypeFor[T](), lifetime: l, deps: append([]reflect.Type(nil), deps...)}
	if f != nil {
		o.factory = func(s *Scope) (any, error) { return f(s) }
	}
	return o
}
func ReplaceDependency[T any](l Lifetime, f func(*Scope) (T, error), deps ...reflect.Type) DependencyOption {
	o := WithDependency(l, f, deps...)
	o.replace = true
	return o
}
func (n *Nancy) ConfigureDependencies(options ...DependencyOption) (*Nancy, error) {
	s := n.Clone()
	s.dependencies = append([]DependencyOption(nil), n.dependencies...)
	for _, o := range options {
		if o.key == nil || o.factory == nil || o.lifetime > Transient {
			return nil, ErrInvalidDependency
		}
		for _, d := range o.deps {
			if d == nil {
				return nil, ErrInvalidDependency
			}
		}
		index := -1
		for i, b := range s.dependencies {
			if b.key == o.key {
				index = i
				break
			}
		}
		if (index >= 0) != o.replace {
			return nil, fmt.Errorf("%w: duplicate binding or missing replacement for %v", ErrInvalidDependency, o.key)
		}
		if index >= 0 {
			s.dependencies[index] = o
		} else {
			s.dependencies = append(s.dependencies, o)
		}
	}
	if err := s.validateDependencies(); err != nil {
		return nil, err
	}
	return s, nil
}
func (n *Nancy) binding(t reflect.Type) (DependencyOption, bool) {
	for _, b := range n.dependencies {
		if b.key == t {
			return b, true
		}
	}
	return DependencyOption{}, false
}
func (n *Nancy) validateDependencies() error {
	for _, b := range n.dependencies {
		if err := n.visitDependency(b.key, map[reflect.Type]bool{}, b.lifetime == Singleton); err != nil {
			return err
		}
	}
	return nil
}
func (n *Nancy) visitDependency(t reflect.Type, path map[reflect.Type]bool, single bool) error {
	if path[t] {
		return ErrDependencyCycle
	}
	b, ok := n.binding(t)
	if !ok {
		if n.dependencyResolver == nil {
			return fmt.Errorf("%w: %v", ErrMissingDependency, t)
		}
		return nil
	}
	if single && b.lifetime == PerRequest {
		return ErrDependencyScope
	}
	path[t] = true
	defer delete(path, t)
	for _, d := range b.deps {
		if err := n.visitDependency(d, path, single); err != nil {
			return err
		}
	}
	return nil
}

type DependencyResolver interface {
	Resolve(context.Context, reflect.Type) (any, Cleanup, bool, error)
}
type DependencyResolverFunc func(context.Context, reflect.Type) (any, Cleanup, bool, error)

func (f DependencyResolverFunc) Resolve(c context.Context, t reflect.Type) (any, Cleanup, bool, error) {
	return f(c, t)
}
func (n *Nancy) WithDependencyResolver(r DependencyResolver) *Nancy {
	if configurationNil(r) {
		panic(ErrInvalidDependency)
	}
	s := n.Clone()
	s.dependencyResolver = r
	return s
}
