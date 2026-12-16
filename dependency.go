package nancygx

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"sync"
)

type DependencySource interface {
	ResolveDependency(reflect.Type) (any, error)
}

func Resolve[T any](source DependencySource) (T, error) {
	var zero T
	if configurationNil(source) {
		return zero, ErrDependencyScope
	}
	v, e := source.ResolveDependency(reflect.TypeFor[T]())
	if e != nil {
		return zero, e
	}
	if v == nil {
		return zero, nil
	}
	out, ok := v.(T)
	if !ok {
		return zero, ErrInvalidDependency
	}
	return out, nil
}

type dependencyKey struct{}
type applicationKey struct{}

func WithDependencyOverride[T any](r *http.Request, v T) *http.Request {
	old, _ := r.Context().Value(dependencyKey{}).(map[reflect.Type]any)
	next := make(map[reflect.Type]any, len(old)+1)
	for k, v := range old {
		next[k] = v
	}
	next[reflect.TypeFor[T]()] = v
	return r.Clone(context.WithValue(r.Context(), dependencyKey{}, next))
}

type dependencyResult struct {
	done  chan struct{}
	value any
	err   error
}
type dependencyCache struct {
	mu      sync.Mutex
	entries map[reflect.Type]*dependencyResult
}

// Scope exposes only declared edges while a constructor executes. Cleanup is owned
// by the existing application or request stack, never by a second container.
type Scope struct {
	app     *Application
	request *Context
	ctx     context.Context
	cache   *dependencyCache
	allowed map[reflect.Type]bool
}

func (s *Scope) Context() context.Context                { return s.ctx }
func (s *Scope) ConfigurationValue(t reflect.Type) Value { return s.app.ConfigurationValue(t) }
func (s *Scope) DeferCleanup(f Cleanup) error {
	if s.request != nil {
		return s.request.DeferCleanup(f)
	}
	return s.app.DeferCleanup(f)
}
func (s *Scope) ResolveDependency(t reflect.Type) (any, error) {
	if s == nil || (s.app == nil && s.request == nil) {
		return nil, ErrDependencyScope
	}
	// Active requests keep borrowing application resources while Shutdown drains.
	// Application constructor scopes, however, cannot outlive their owner.
	if s.request == nil {
		s.app.mu.Lock()
		closed := s.app.stopping || s.app.closed
		s.app.mu.Unlock()
		if closed {
			return nil, ErrDependencyScope
		}
	}
	if s.allowed != nil && !s.allowed[t] {
		return nil, ErrUndeclaredDependency
	}
	if s.request != nil {
		r := s.request.scope
		r.mu.Lock()
		closed := r.closed
		r.mu.Unlock()
		if closed {
			return nil, ErrDependencyScope
		}
		if err := context.Cause(s.ctx); err != nil {
			return nil, err
		}
		overrides, _ := s.ctx.Value(dependencyKey{}).(map[reflect.Type]any)
		if v, ok := overrides[t]; ok {
			return v, nil
		}
	}
	if err := context.Cause(s.ctx); err != nil {
		return nil, err
	}
	if s.app == nil {
		return nil, ErrMissingDependency
	}
	b, ok := s.app.n.binding(t)
	if !ok {
		return s.host(t)
	}
	if b.lifetime == PerRequest && s.request == nil {
		return nil, ErrDependencyScope
	}
	owner := s
	cache := s.cache
	if b.lifetime == Singleton {
		owner = s.app.dependencyScope
		cache = owner.cache
	}
	if b.lifetime == Transient {
		return owner.construct(b)
	}
	cache.mu.Lock()
	if cache.entries == nil {
		cache.entries = make(map[reflect.Type]*dependencyResult)
	}
	if r, ok := cache.entries[t]; ok {
		cache.mu.Unlock()
		select {
		case <-s.ctx.Done():
			return nil, context.Cause(s.ctx)
		case <-r.done:
			return r.value, r.err
		}
	}
	r := &dependencyResult{done: make(chan struct{}), err: ErrInvalidDependency}
	cache.entries[t] = r
	cache.mu.Unlock()
	defer close(r.done)
	r.value, r.err = owner.construct(b)
	return r.value, r.err
}
func (s *Scope) construct(b DependencyOption) (v any, err error) {
	child := *s
	child.allowed = make(map[reflect.Type]bool, len(b.deps))
	for _, d := range b.deps {
		child.allowed[d] = true
	}
	callback := safeLifecycle
	if s.request != nil {
		callback = requestCallback
	}
	err = callback(func() error { var e error; v, e = b.factory(&child); return e })
	if err == nil && !dependencyValueValid(v, b.key) {
		err = ErrInvalidDependency
	}
	return v, err
}
func dependencyValueValid(v any, t reflect.Type) bool {
	if configurationNil(v) {
		return false
	}
	return reflect.TypeOf(v).AssignableTo(t)
}
func (s *Scope) host(t reflect.Type) (any, error) {
	h := s.app.n.dependencyResolver
	if h == nil {
		return nil, ErrMissingDependency
	}
	var v any
	var cleanup Cleanup
	var found bool
	callback := safeLifecycle
	if s.request != nil {
		callback = teardownCallback
	}
	err := callback(func() error { var e error; v, cleanup, found, e = h.Resolve(s.ctx, t); return e })
	if cleanup != nil {
		if e := s.DeferCleanup(cleanup); e != nil {
			err = errors.Join(err, e, safeLifecycle(func() error { return cleanup(s.ctx) }))
		}
	}
	if s.request != nil && err == http.ErrAbortHandler {
		panic(err)
	}
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrMissingDependency
	}
	if !dependencyValueValid(v, t) {
		return nil, ErrInvalidDependency
	}
	return v, nil
}
func (a *Application) ResolveDependency(t reflect.Type) (any, error) {
	a.mu.Lock()
	closed := a.stopping
	a.mu.Unlock()
	if closed {
		return nil, ErrDependencyScope
	}
	b, ok := a.n.binding(t)
	if !ok {
		return nil, ErrMissingDependency
	}
	if b.lifetime != Singleton {
		return nil, ErrDependencyScope
	}
	return a.dependencyScope.ResolveDependency(t)
}
func (c *Context) ResolveDependency(t reflect.Type) (any, error) {
	if c == nil || c.scope == nil || c.scope.dependencies == nil {
		return nil, ErrDependencyScope
	}
	v, err := c.scope.dependencies.ResolveDependency(t)
	if err != nil {
		return nil, &ExecutionError{StageDependency, err}
	}
	return v, nil
}
func (a *Application) prewarm(ctx context.Context) error {
	s := &Scope{app: a, ctx: ctx, cache: &dependencyCache{}}
	a.dependencyScope = s
	// Process every declared vertex with registration-order ties. Only singletons
	// are constructed here; transient resources arise only through declared lookups.
	done := make(map[reflect.Type]bool)
	for len(done) < len(a.n.dependencies) {
		progressed := false
		for _, b := range a.n.dependencies {
			if done[b.key] {
				continue
			}
			ready := true
			for _, d := range b.deps {
				if _, local := a.n.binding(d); local && !done[d] {
					ready = false
					break
				}
			}
			if !ready {
				continue
			}
			done[b.key] = true
			progressed = true
			if b.lifetime == Singleton {
				if _, e := s.ResolveDependency(b.key); e != nil {
					return e
				}
			}
			break
		}
		if !progressed {
			return ErrDependencyCycle
		}
	}
	s.ctx = a.ctx
	return nil
}
