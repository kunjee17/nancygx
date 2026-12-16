package nancygx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestApplicationStartupTransaction(t *testing.T) {
	var events []string
	boom := errors.New("boom")
	n := New("/").WithStartup("a", func(ctx context.Context, a *Application) error {
		if a.Ready() {
			t.Fatal("ready during startup")
		}
		events = append(events, "start")
		return a.DeferCleanup(func(context.Context) error { events = append(events, "close"); return nil })
	}).WithStartup("b", func(context.Context, *Application) error { return boom })
	a, e := n.Build(context.Background())
	if a != nil || !errors.Is(e, boom) || len(events) != 2 || events[1] != "close" {
		t.Fatalf("%v %v %v", a, e, events)
	}
}
func TestRequestLifecyclePaths(t *testing.T) {
	for _, path := range []string{"/", "/missing"} {
		var retained *Context
		calls := 0
		n := New("/").WithRequestStartup("start", func(c *Context) error {
			retained = c
			return c.DeferCleanup(func(context.Context) error { calls++; return nil })
		}).WithRequestTeardown("end", func(c *Context) error {
			if c != retained || c.Response == nil {
				t.Error("context identity/response")
			}
			return nil
		}).Get("/", func(c *Context) string {
			if c != retained {
				t.Error("identity")
			}
			return "ok"
		})
		n.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", path, nil))
		if calls != 1 {
			t.Fatal(calls)
		}
	}
}

func TestApplicationShutdownOwnership(t *testing.T) {
	entered, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	closed := 0
	n := New("/").WithStartup("init", func(ctx context.Context, a *Application) error {
		return a.DeferCleanup(func(context.Context) error { closed++; return nil })
	}).Get("/", func(c *Context) string { close(entered); <-release; return "ok" })
	a, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	go func() {
		defer close(finished)
		a.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	}()
	<-entered
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !errors.Is(a.Shutdown(ctx), context.Canceled) || closed != 0 {
		t.Fatal("closed active resource")
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
	close(release)
	<-finished
	if e := a.Close(); e != nil {
		t.Fatal(e)
	}
	if e := a.Shutdown(context.Background()); e != nil || closed != 1 {
		t.Fatal(e, closed)
	}
	if !errors.Is(a.DeferCleanup(func(context.Context) error { return nil }), ErrApplicationClosed) {
		t.Fatal("late cleanup")
	}
}
func TestLifecycleRegistrationAndInclude(t *testing.T) {
	var order []string
	hook := func(s string) StartupHook {
		return func(context.Context, *Application) error { order = append(order, s); return nil }
	}
	n := New("/").WithStartup("a", hook("a")).Include(New("/b").WithStartup("b", hook("b"))).WithStartup("c", hook("c")).ReplaceStartup("b", hook("B"))
	a, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	if len(order) != 3 || order[1] != "B" {
		t.Fatal(order)
	}
	w := httptest.NewRecorder()
	n.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
	for _, f := range []func(){func() { n.WithStartup("a", hook("x")) }, func() { n.ReplaceStartup("missing", hook("x")) }, func() { n.WithStartup("", hook("x")) }, func() { n.WithStartup("x", nil) }, func() { n.Include(New("/").WithStartup("a", hook("x"))) }} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("expected panic")
				}
			}()
			f()
		}()
	}
	if _, e := n.Build(nil); e == nil {
		t.Fatal("nil context")
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	sentinel := errors.New("cancel")
	cancel(sentinel)
	if _, e := n.Build(ctx); !errors.Is(e, sentinel) {
		t.Fatal(e)
	}
}
func TestLifecycleFailuresAndRequestOrder(t *testing.T) {
	sentinel := errors.New("secret")
	n := New("/").WithStartup("panic", func(ctx context.Context, a *Application) error {
		a.DeferCleanup(func(context.Context) error { return sentinel })
		panic("hidden")
	})
	if _, e := n.Build(context.Background()); !errors.Is(e, sentinel) || !errors.Is(e, ErrApplicationStartup) {
		t.Fatal(e)
	}
	var retained *Context
	var order []string
	r := New("/").WithRequestStartup("a", func(c *Context) error {
		retained = c
		c.DeferCleanup(func(context.Context) error { order = append(order, "cleanup"); return sentinel })
		return sentinel
	}).WithRequestStartup("b", func(*Context) error { t.Error("later startup"); return nil }).WithRequestTeardown("a", func(c *Context) error { order = append(order, "a"); return sentinel }).WithRequestTeardown("b", func(c *Context) error { order = append(order, "b"); panic("teardown") }).Get("/", func() string { t.Error("handler"); return "bad" })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 500 || w.Body.Len() != 0 || len(order) != 3 || order[0] != "b" || len(retained.CleanupErrors()) != 3 {
		t.Fatal(w, order, retained.CleanupErrors())
	}
	if !errors.Is(retained.DeferCleanup(func(context.Context) error { return nil }), ErrRequestScopeClosed) {
		t.Fatal("scope open")
	}
}

func TestApplicationRuntimeIndependentAndCancellation(t *testing.T) {
	startup, cancel := context.WithCancel(context.WithValue(context.Background(), "key", "value"))
	n := New("/").WithStartup("a", func(ctx context.Context, a *Application) error {
		if a.Context().Value("key") != ctx.Value("key") {
			t.Error("values")
		}
		return nil
	})
	a, e := n.Build(startup)
	if e != nil {
		t.Fatal(e)
	}
	cancel()
	if a.Context().Err() != nil {
		t.Fatal("startup owns runtime")
	}
	if !a.Ready() {
		t.Fatal("not ready")
	}
	b, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	a.Close()
	if b.Context().Err() != nil {
		t.Fatal("shared runtime")
	}
	b.Close()
}
func TestRequestLifecycleNativeAbort(t *testing.T) {
	cleaned := false
	n := New("/").WithRequestStartup("a", func(c *Context) error {
		c.DeferCleanup(func(context.Context) error { cleaned = true; return nil })
		return http.ErrAbortHandler
	})
	func() {
		defer func() {
			if recover() != http.ErrAbortHandler {
				t.Error("abort lost")
			}
		}()
		n.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	}()
	if !cleaned {
		t.Fatal("cleanup skipped")
	}
}
