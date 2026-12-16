package nancygx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestDependencyLifetimesPublic(t *testing.T) {
	calls := 0
	n, err := New("/").ConfigureDependencies(WithDependency(Singleton, func(s *Scope) (*int, error) { calls++; v := calls; return &v, nil }))
	if err != nil {
		t.Fatal(err)
	}
	n = n.WithStartup("check", func(_ context.Context, a *Application) error { _, e := Resolve[*int](a); return e })
	a, err := n.Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	x, e := Resolve[*int](a)
	y, _ := Resolve[*int](a)
	if e != nil || x != y || calls != 1 {
		t.Fatal(x, y, e, calls)
	}
}
func TestDependencyGraph(t *testing.T) {
	_, e := New("/").ConfigureDependencies(WithDependency[int](Singleton, nil))
	if !errors.Is(e, ErrInvalidDependency) {
		t.Fatal(e)
	}
}

type depA struct{ id int64 }
type depB struct{}
type depC struct{}

func mustDependencies(t *testing.T, n *Nancy, opts ...DependencyOption) *Nancy {
	t.Helper()
	s, e := n.ConfigureDependencies(opts...)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func TestDependencyGraphValidation(t *testing.T) {
	a, b, c := reflect.TypeFor[*depA](), reflect.TypeFor[*depB](), reflect.TypeFor[*depC]()
	fa := func(*Scope) (*depA, error) { return &depA{}, nil }
	fb := func(*Scope) (*depB, error) { return &depB{}, nil }
	fc := func(*Scope) (*depC, error) { return &depC{}, nil }
	cases := []struct {
		name    string
		options []DependencyOption
		want    error
	}{
		{"cycle", []DependencyOption{WithDependency(Singleton, fa, b), WithDependency(Singleton, fb, a)}, ErrDependencyCycle},
		{"missing", []DependencyOption{WithDependency(Singleton, fa, b)}, ErrMissingDependency},
		{"captive", []DependencyOption{WithDependency(Singleton, fa, b), WithDependency(Transient, fb, c), WithDependency(PerRequest, fc)}, ErrDependencyScope},
		{"duplicate", []DependencyOption{WithDependency(Singleton, fa), WithDependency(Singleton, fa)}, ErrInvalidDependency},
		{"replace missing", []DependencyOption{ReplaceDependency(Singleton, fa)}, ErrInvalidDependency},
		{"null edge", []DependencyOption{WithDependency(Singleton, fa, nil)}, ErrInvalidDependency},
		{"lifetime", []DependencyOption{WithDependency(Lifetime(255), fa)}, ErrInvalidDependency},
		{"empty", []DependencyOption{{}}, ErrInvalidDependency},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			n := New("/")
			_, e := n.ConfigureDependencies(tt.options...)
			if !errors.Is(e, tt.want) || len(n.dependencies) != 0 {
				t.Fatal(e)
			}
		})
	}
	n := mustDependencies(t, New("/"), WithDependency(Singleton, fa))
	m := mustDependencies(t, n, ReplaceDependency(Transient, fa))
	if n.dependencies[0].lifetime != Singleton || m.dependencies[0].lifetime != Transient {
		t.Fatal("snapshot")
	}
}
func TestDependencyFactoryFailures(t *testing.T) {
	cause := errors.New("factory cause")
	for _, mode := range []string{"error", "panic", "nil", "undeclared"} {
		t.Run(mode, func(t *testing.T) {
			var calls int
			n := mustDependencies(t, New("/"), WithDependency(Singleton, func(s *Scope) (*depA, error) {
				calls++
				switch mode {
				case "error":
					return nil, cause
				case "panic":
					panic(cause)
				case "undeclared":
					_, e := Resolve[*depB](s)
					return nil, e
				}
				return nil, nil
			}))
			_, e := n.Build(context.Background())
			want := cause
			if mode == "nil" {
				want = ErrInvalidDependency
			}
			if mode == "undeclared" {
				want = ErrUndeclaredDependency
			}
			if !errors.Is(e, want) || calls != 1 {
				t.Fatal(e, calls)
			}
		})
	}
	var source *Scope
	if _, e := Resolve[int](source); !errors.Is(e, ErrDependencyScope) {
		t.Fatal(e)
	}
}
func TestDependencyRequestsConcurrent(t *testing.T) {
	var count atomic.Int64
	n := mustDependencies(t, New("/"), WithDependency(PerRequest, func(s *Scope) (*depA, error) { return &depA{count.Add(1)}, nil }), WithDependency(Transient, func(s *Scope) (*depB, error) { return &depB{}, nil }))
	// A nonzero-sized request dependency demonstrates exact identity and isolation.
	n = n.Get("/", func(c *Context) string {
		var wg sync.WaitGroup
		values := make(chan *depA, 20)
		errs := make(chan error, 20)
		for i := 0; i < 20; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); v, e := Resolve[*depA](c); values <- v; errs <- e }()
		}
		wg.Wait()
		close(values)
		close(errs)
		var first *depA
		for v := range values {
			if first == nil {
				first = v
			}
			if v != first {
				t.Error("request identity")
			}
		}
		for e := range errs {
			if e != nil {
				t.Error(e)
			}
		}
		return fmt.Sprint(first.id)
	})
	a, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	if _, e := Resolve[*depA](a); !errors.Is(e, ErrDependencyScope) {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	results := make(chan string, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			a.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
			results <- w.Body.String()
		}()
	}
	wg.Wait()
	close(results)
	seen := map[string]bool{}
	for result := range results {
		if seen[result] {
			t.Fatal("cross request identity")
		}
		seen[result] = true
	}
	if count.Load() != 10 {
		t.Fatal(count.Load())
	}
	w := httptest.NewRecorder()
	n.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
}
func TestDependencyCleanupOwnership(t *testing.T) {
	var order []int
	cause := errors.New("failure")
	closeCause := errors.New("cleanup")
	n := mustDependencies(t, New("/"), WithDependency(Transient, func(s *Scope) (*depB, error) {
		s.DeferCleanup(func(context.Context) error { order = append(order, 1); return closeCause })
		return &depB{}, nil
	}), WithDependency(Singleton, func(s *Scope) (*depA, error) {
		if _, e := Resolve[*depB](s); e != nil {
			return nil, e
		}
		s.DeferCleanup(func(context.Context) error { order = append(order, 2); return nil })
		return nil, cause
	}, reflect.TypeFor[*depB]()))
	_, e := n.Build(context.Background())
	if !errors.Is(e, cause) || !errors.Is(e, closeCause) || !reflect.DeepEqual(order, []int{2, 1}) {
		t.Fatal(e, order)
	}
}
func TestDependencyOverridesAndHostResolver(t *testing.T) {
	var hostCalls, localCalls, cleanups int
	host := DependencyResolverFunc(func(_ context.Context, key reflect.Type) (any, Cleanup, bool, error) {
		hostCalls++
		return "host", func(context.Context) error { cleanups++; return nil }, true, nil
	})
	n := mustDependencies(t, New("/").WithDependencyResolver(host), WithDependency(PerRequest, func(*Scope) (*depA, error) { localCalls++; return &depA{1}, nil }))
	n = n.Get("/", func(c *Context) string {
		a, e := Resolve[*depA](c)
		if e != nil {
			t.Error(e)
		}
		v, e := Resolve[string](c)
		if e != nil {
			t.Error(e)
		}
		if a == nil {
			return "nil:" + v
		}
		return fmt.Sprintf("%d:%s", a.id, v)
	})
	a, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	original := httptest.NewRequest("GET", "/", nil)
	r := WithDependencyOverride(original, &depA{2})
	r = WithDependencyOverride[*depA](r, nil)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Body.String() != "nil:host" || localCalls != 0 || cleanups != 1 {
		t.Fatal(w.Body.String(), localCalls, cleanups)
	}
	w = httptest.NewRecorder()
	a.ServeHTTP(w, original)
	if w.Body.String() != "1:host" || localCalls != 1 || hostCalls != 2 {
		t.Fatal(w.Body.String(), localCalls, hostCalls)
	}
}
func TestRequestCleanupOriginalCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	called := false
	n := New("/").Get("/", func(c *Context) string {
		c.DeferCleanup(func(got context.Context) error {
			called = true
			if got != ctx || !errors.Is(context.Cause(got), context.Canceled) {
				t.Error("cleanup context changed")
			}
			return nil
		})
		cancel()
		return "ok"
	})
	n.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil).WithContext(ctx))
	if !called {
		t.Fatal("cleanup missing")
	}
}
func TestManagedModuleState(t *testing.T) {
	var calls, closed int
	child := New("/child").WithID("child").WithManagedState(func(c *Context) (any, Cleanup, error) {
		calls++
		return "child", func(context.Context) error { closed++; return nil }, nil
	}).Get("/", func(c *Context) string { return c.ModuleState.(string) })
	n := New("/").WithID("root").WithManagedState(func(*Context) (any, Cleanup, error) { t.Error("unselected factory"); return nil, nil, nil }).Include(child)
	w := httptest.NewRecorder()
	n.ServeHTTP(w, httptest.NewRequest("GET", "/child/", nil))
	if w.Body.String() != "child" || calls != 1 || closed != 1 {
		t.Fatal(w.Body.String(), calls, closed)
	}
	w = httptest.NewRecorder()
	n.ServeHTTP(w, WithStateOverride(httptest.NewRequest("GET", "/child/", nil), "child", "override"))
	if w.Body.String() != "override" || calls != 1 || closed != 1 {
		t.Fatal(w.Body.String(), calls, closed)
	}
}

var _ http.Handler = (*Application)(nil)

type observedDependencyContext struct {
	context.Context
	observed chan struct{}
	once     sync.Once
}

func (c *observedDependencyContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.observed) })
	return c.Context.Done()
}
func TestDependencyWaitCancellationAndFailureCache(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	cause := errors.New("ctor failed")
	var calls atomic.Int64
	n := mustDependencies(t, New("/"), WithDependency(PerRequest, func(s *Scope) (*depA, error) { calls.Add(1); close(entered); <-release; return nil, cause }))
	n = n.Get("/", func(c *Context) string {
		ctx, cancel := context.WithCancel(c.Request.Context())
		s := c.scope.dependencies
		observed := &observedDependencyContext{Context: ctx, observed: make(chan struct{})}
		s.ctx = observed
		result := make(chan error, 1)
		go func() { _, e := Resolve[*depA](c); result <- e }()
		<-entered
		waiter := make(chan error, 1)
		go func() { _, e := Resolve[*depA](c); waiter <- e }()
		<-observed.observed
		cancel()
		if e := <-waiter; !errors.Is(e, context.Canceled) {
			t.Error(e)
		}
		close(release)
		if e := <-result; !errors.Is(e, cause) {
			t.Error(e)
		}
		return "ok"
	})
	a, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
	// Failed construction is cached even when another lookup follows synchronously.
	calls.Store(0)
	n = mustDependencies(t, New("/"), WithDependency(PerRequest, func(*Scope) (*depA, error) { calls.Add(1); return nil, cause })).Get("/", func(c *Context) string {
		for i := 0; i < 2; i++ {
			if _, e := Resolve[*depA](c); !errors.Is(e, cause) {
				t.Error(e)
			}
		}
		return "ok"
	})
	b, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	b.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if calls.Load() != 1 {
		t.Fatal(calls.Load())
	}
}
func TestDependencyTransientAndPrewarmOrder(t *testing.T) {
	var order []string
	calls := 0
	n := mustDependencies(t, New("/"), WithDependency(Singleton, func(s *Scope) (*depA, error) {
		order = append(order, "a")
		_, e := Resolve[*depC](s)
		return &depA{}, e
	}, reflect.TypeFor[*depC]()), WithDependency(Singleton, func(*Scope) (*depB, error) { order = append(order, "b"); return &depB{}, nil }), WithDependency(Transient, func(*Scope) (*depC, error) { calls++; return &depC{}, nil }))
	a, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	if !reflect.DeepEqual(order, []string{"b", "a"}) || calls != 1 {
		t.Fatal(order, calls)
	}
	b, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	x, _ := Resolve[*depA](a)
	y, _ := Resolve[*depA](b)
	if x == y || calls != 2 {
		t.Fatal("app identity", calls)
	}
}
func TestDependencyHostFailuresAndInclude(t *testing.T) {
	cause := errors.New("host")
	for _, mode := range []string{"missing", "nil", "wrong", "error", "panic"} {
		t.Run(mode, func(t *testing.T) {
			closed := 0
			n := New("/").WithDependencyResolver(DependencyResolverFunc(func(context.Context, reflect.Type) (any, Cleanup, bool, error) {
				cleanup := func(context.Context) error { closed++; return nil }
				switch mode {
				case "missing":
					return nil, cleanup, false, nil
				case "nil":
					return nil, cleanup, true, nil
				case "wrong":
					return 3, cleanup, true, nil
				case "panic":
					panic(cause)
				}
				return nil, cleanup, true, cause
			})).Get("/", func(c *Context) string {
				_, e := Resolve[string](c)
				want := ErrInvalidDependency
				if mode == "missing" {
					want = ErrMissingDependency
				}
				if mode == "error" || mode == "panic" {
					want = cause
				}
				if !errors.Is(e, want) {
					t.Error(e)
				}
				return "ok"
			})
			a, e := n.Build(context.Background())
			if e != nil {
				t.Fatal(e)
			}
			defer a.Close()
			a.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
			if mode != "panic" && closed != 1 {
				t.Fatal(closed)
			}
		})
	}
	f := func(*Scope) (*depA, error) { return &depA{}, nil }
	child := mustDependencies(t, New("/child"), WithDependency(Singleton, f))
	root := New("/")
	combined := root.Include(child)
	if len(root.dependencies) != 0 || len(combined.dependencies) != 1 {
		t.Fatal("include snapshot")
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("duplicate include accepted")
			}
		}()
		combined.Include(child)
	}()
}
func TestDependencyRequestCleanupAndNativeAbort(t *testing.T) {
	var order []int
	n := mustDependencies(t, New("/"), WithDependency(PerRequest, func(s *Scope) (*depA, error) {
		s.DeferCleanup(func(context.Context) error { order = append(order, 1); return nil })
		panic(http.ErrAbortHandler)
	})).Get("/", func(c *Context) string {
		c.DeferCleanup(func(context.Context) error { order = append(order, 0); return nil })
		Resolve[*depA](c)
		return "unreachable"
	})
	a, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	func() {
		defer func() {
			if p := recover(); p != http.ErrAbortHandler {
				t.Error(p)
			}
		}()
		a.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	}()
	if !reflect.DeepEqual(order, []int{1, 0}) {
		t.Fatal(order)
	}
}

type depInterface interface{ Read([]byte) (int, error) }

func TestDependencyExactKeysConfigurationAndBorrowing(t *testing.T) {
	config := struct{ Label string }{"configured"}
	base, e := New("/").Configure(WithConfig(config))
	if e != nil {
		t.Fatal(e)
	}
	n := mustDependencies(t, base, WithDependency[depInterface](Singleton, func(s *Scope) (depInterface, error) {
		v, e := Config[struct{ Label string }](s)
		if e != nil {
			return nil, e
		}
		if v.Label != "configured" || s.Context() == nil {
			t.Error(v)
		}
		return strings.NewReader(v.Label), nil
	}))
	var saved *Context
	n = n.Get("/", func(c *Context) string {
		saved = c
		v, e := Resolve[depInterface](c)
		if e != nil {
			t.Error(e)
		}
		if v != nil {
			if _, e := Resolve[*strings.Reader](c); !errors.Is(e, ErrMissingDependency) {
				t.Error("widened", e)
			}
		}
		return "ok"
	})
	a, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	original := httptest.NewRequest("GET", "/", strings.NewReader("body"))
	a.ServeHTTP(httptest.NewRecorder(), original)
	r := WithDependencyOverride[depInterface](original, nil)
	r = WithDependencyOverride(r, "unused")
	a.ServeHTTP(httptest.NewRecorder(), r)
	body, e := io.ReadAll(original.Body)
	if e != nil || string(body) != "body" || original.Context().Value(dependencyKey{}) != nil {
		t.Fatal(string(body), e)
	}
	saved.scope.mu.Lock()
	closed := saved.scope.closed
	saved.scope.mu.Unlock()
	if !closed {
		t.Fatal("scope alive")
	}
	if _, e := Resolve[depInterface](saved); !errors.Is(e, ErrDependencyScope) {
		t.Fatal(e)
	}
	a.Close()
	if _, e := Resolve[depInterface](a); !errors.Is(e, ErrDependencyScope) {
		t.Fatal(e)
	}
}
func TestDependencyReceivingHostAndNoFallback(t *testing.T) {
	var rootCalls, childCalls int
	cause := errors.New("local failure")
	rootHost := DependencyResolverFunc(func(context.Context, reflect.Type) (any, Cleanup, bool, error) {
		rootCalls++
		return "root", nil, true, nil
	})
	childHost := DependencyResolverFunc(func(context.Context, reflect.Type) (any, Cleanup, bool, error) {
		childCalls++
		return "child", nil, true, nil
	})
	child := New("/child").WithDependencyResolver(childHost).Get("/", func(c *Context) string {
		v, e := Resolve[string](c)
		if e != nil {
			t.Error(e)
		}
		return v
	})
	n := New("/").WithDependencyResolver(rootHost).Include(child)
	a, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "/child/", nil))
	if w.Body.String() != "root" || rootCalls != 1 || childCalls != 0 {
		t.Fatal(w.Body.String(), rootCalls, childCalls)
	}
	n = mustDependencies(t, New("/").WithDependencyResolver(rootHost), WithDependency(PerRequest, func(*Scope) (string, error) { return "", cause })).Get("/", func(c *Context) string {
		_, e := Resolve[string](c)
		if !errors.Is(e, cause) {
			t.Error(e)
		}
		return "ok"
	})
	b, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	b.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if rootCalls != 1 {
		t.Fatal("fallback")
	}
}
func TestManagedStateErrorsOverridesAndConcurrent(t *testing.T) {
	var calls, closed atomic.Int64
	cause := errors.New("state failure")
	old := New("/").WithID("managed").WithManagedState(func(c *Context) (any, Cleanup, error) {
		calls.Add(1)
		return nil, func(context.Context) error { closed.Add(1); return nil }, cause
	}).Get("/", func(*Context) string { return "handler" })
	replaced := old.WithState(func(*Context) (any, error) { return nil, nil })
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			old.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
			if w.Code != 500 {
				t.Error(w.Code)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 10 || closed.Load() != 10 {
		t.Fatal(calls.Load(), closed.Load())
	}
	for _, n := range []*Nancy{old, replaced} {
		w := httptest.NewRecorder()
		n.ServeHTTP(w, WithStateOverride(httptest.NewRequest("GET", "/", nil), "managed", nil))
		if w.Code != 200 || w.Body.String() != "handler" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	replaced.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 || calls.Load() != 10 {
		t.Fatal(w.Code, calls.Load())
	}
}

func TestDependencyTransientRequestOwnership(t *testing.T) {
	var count int
	var order []int
	n := mustDependencies(t, New("/"), WithDependency(Transient, func(s *Scope) (*depA, error) {
		count++
		v := &depA{int64(count)}
		s.DeferCleanup(func(context.Context) error { order = append(order, int(v.id)); return nil })
		return v, nil
	})).Get("/", func(c *Context) string {
		x, e := Resolve[*depA](c)
		if e != nil {
			t.Error(e)
		}
		y, e := Resolve[*depA](c)
		if e != nil || x == y {
			t.Error("transient identity", e)
		}
		return "ok"
	})
	a, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if !reflect.DeepEqual(order, []int{2, 1}) {
		t.Fatal(order)
	}
}

func TestDependencyBareNancyOverride(t *testing.T) {
	var saved *Context
	n := New("/").Get("/", func(c *Context) string {
		saved = c
		v, e := Resolve[string](c)
		if e != nil {
			t.Error(e)
		}
		return v
	})
	original := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	n.ServeHTTP(w, WithDependencyOverride(original, "bare"))
	if w.Code != 200 || w.Body.String() != "bare" {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, e := Resolve[string](saved); !errors.Is(e, ErrDependencyScope) {
		t.Fatal(e)
	}
}
func TestDependencyRetainedApplicationScopeClosed(t *testing.T) {
	var retained *Scope
	transientCalls, hostCalls := 0, 0
	n := New("/").WithDependencyResolver(DependencyResolverFunc(func(context.Context, reflect.Type) (any, Cleanup, bool, error) {
		hostCalls++
		return "host", nil, true, nil
	}))
	n = mustDependencies(t, n, WithDependency(Singleton, func(s *Scope) (*depA, error) { retained = s; _, e := Resolve[*depB](s); return &depA{}, e }, reflect.TypeFor[*depC](), reflect.TypeFor[*depB](), reflect.TypeFor[string]()), WithDependency(Transient, func(*Scope) (*depB, error) { transientCalls++; return &depB{}, nil }), WithDependency(Singleton, func(*Scope) (*depC, error) { return &depC{}, nil }))
	a, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if transientCalls != 1 {
		t.Fatal(transientCalls)
	}
	if e := a.Close(); e != nil {
		t.Fatal(e)
	}
	for _, key := range []reflect.Type{reflect.TypeFor[*depC](), reflect.TypeFor[*depB](), reflect.TypeFor[string]()} {
		if _, e := retained.ResolveDependency(key); !errors.Is(e, ErrDependencyScope) {
			t.Errorf("%v: %v", key, e)
		}
	}
	if transientCalls != 1 || hostCalls != 0 {
		t.Fatal(transientCalls, hostCalls)
	}
}

func TestDependencyActiveRequestDuringDrain(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	n := mustDependencies(t, New("/"), WithDependency(Singleton, func(*Scope) (*depA, error) { return &depA{}, nil }), WithDependency(Transient, func(s *Scope) (*depB, error) {
		if e := s.DeferCleanup(func(context.Context) error { return nil }); e != nil {
			return nil, e
		}
		return &depB{}, nil
	})).Get("/", func(c *Context) string {
		close(entered)
		<-release
		if _, e := Resolve[*depA](c); e != nil {
			t.Error(e)
		}
		if _, e := Resolve[*depB](c); e != nil {
			t.Error(e)
		}
		return "ok"
	})
	a, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	served := make(chan struct{})
	go func() { defer close(served); a.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil)) }()
	<-entered
	observed := &observedDependencyContext{Context: context.Background(), observed: make(chan struct{})}
	shutdown := make(chan error, 1)
	go func() { shutdown <- a.Shutdown(observed) }()
	<-observed.observed
	close(release)
	<-served
	if e := <-shutdown; e != nil {
		t.Fatal(e)
	}
}
