package nancygx

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestModuleIdentitySnapshotsAndCatalogCopies(t *testing.T) {
	m := New("/m").Get("/x", func() string { return "ok" })
	named := m.WithID("M")
	app := New("/").Include(named).WithID("root")
	if m.ID() != "" || app.Routes()[0].ModuleID != "M" {
		t.Fatal("identity leaked")
	}
	r := app.Routes()
	r[0].Path = "bad"
	mods := app.Modules()
	mods[1].Routes[0].Path = "bad"
	mods[1].ID = "bad"
	if app.Routes()[0].Path != "/m/x" || app.Modules()[1].Routes[0].Path != "/m/x" || app.Modules()[1].ID != "M" {
		t.Fatal("metadata mutation leaked on reread")
	}
	w := httptest.NewRecorder()
	app.Clone().ServeHTTP(w, httptest.NewRequest("GET", "/m/x", nil))
	if w.Body.String() != "ok" {
		t.Fatal(w)
	}
}
func TestRequestStateFactoryIsolation(t *testing.T) {
	var mu sync.Mutex
	seen := map[*int]bool{}
	factoryCalls, completed := 0, 0
	app := New("/").WithID("state").WithState(func(*Context) (any, error) { mu.Lock(); factoryCalls++; mu.Unlock(); return new(int), nil }).Get("/", func(c *Context) string {
		p := c.ModuleState.(*int)
		mu.Lock()
		defer mu.Unlock()
		if seen[p] {
			t.Error("shared state")
		}
		seen[p] = true
		completed++
		return fmt.Sprint(*p)
	})
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			app.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
			if w.Code != 200 || w.Body.String() != "0" {
				t.Errorf("request status/body = %d/%q, want 200/0", w.Code, w.Body.String())
			}
		}()
	}
	wg.Wait()
	if completed != 20 || len(seen) != 20 || factoryCalls != 20 {
		t.Fatalf("completed/distinct/factories = %d/%d/%d, want 20/20/20", completed, len(seen), factoryCalls)
	}
}
func TestCatalogOrderOverridesAndExternalModules(t *testing.T) {
	calls := 0
	c := NewCatalog().Module("m", func() (*Nancy, error) { t.Fatal("replaced"); return nil, nil }).ReplaceModule("m", func() (*Nancy, error) { calls++; return New("/m"), nil })
	base := New("/")
	for range 2 {
		app, err := c.Build(base)
		if err != nil || len(app.Modules()) != 2 {
			t.Fatal(err)
		}
	}
	if calls != 2 || len(base.Modules()) != 1 {
		t.Fatal(calls)
	}
}

func expectPanicIs(t *testing.T, target error, f func()) {
	t.Helper()
	defer func() {
		p := recover()
		e, ok := p.(error)
		if !ok || !errors.Is(e, target) {
			t.Errorf("panic = %v, want %v", p, target)
		}
	}()
	f()
}
func TestModuleValidationAndLocalOwnership(t *testing.T) {
	for _, id := range []string{"", "a b", "a\n", "\xff", "a\u00a0b"} {
		expectPanicIs(t, ErrInvalidModule, func() { New("/").WithID(id) })
	}
	expectPanicIs(t, ErrDuplicateModule, func() { New("/").Include(New("/a").WithID("x"), New("/b").WithID("x")) })
	expectPanicIs(t, ErrInvalidModule, func() { New("/").Include(nil) })
	app := New("/").Include(New("/same").WithID("a"), New("/same").WithID("A"), New("/same"), New("/same"))
	if len(app.Modules()) != 5 {
		t.Fatal(app.Modules())
	}
	child := New("/child").WithID("child").Get("/", func(c *Context) string {
		if c.ModuleState != nil {
			t.Error("parent state leaked")
		}
		return c.Route.ModuleID
	})
	parent := New("/").Include(child).WithState(func(*Context) (any, error) { t.Error("parent factory"); return nil, nil }).WithID("parent")
	w := httptest.NewRecorder()
	parent.ServeHTTP(w, httptest.NewRequest("GET", "/child/", nil))
	if w.Body.String() != "child" {
		t.Fatal(w.Body)
	}
}
func TestStateErrorsOverridesAndOrdering(t *testing.T) {
	for _, kind := range []string{"error", "panic", "abort"} {
		t.Run(kind, func(t *testing.T) {
			app := New("/").WithID("m").WithState(func(*Context) (any, error) {
				switch kind {
				case "error":
					return nil, errors.New("secret")
				case "panic":
					panic("secret")
				default:
					panic(http.ErrAbortHandler)
				}
			}).Before(func(*Context) *Response { t.Error("hook ran"); return nil }).Get("/", func() string { t.Error("handler ran"); return "bad" })
			if kind == "abort" {
				expectPanicIs(t, http.ErrAbortHandler, func() { app.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil)) })
				return
			}
			w := httptest.NewRecorder()
			app.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
			if w.Code != 500 || w.Body.Len() != 0 {
				t.Fatal(w)
			}
		})
	}
	calls := 0
	var expectedHookState any
	hookCalls := 0
	app := New("/").WithID("m").WithState(func(c *Context) (any, error) {
		calls++
		if c.Params["id"] != "ok" {
			t.Error(c.Params)
		}
		return "factory", nil
	}).Before(func(c *Context) *Response {
		hookCalls++
		if c.ModuleState != expectedHookState {
			t.Error(c.ModuleState)
		}
		return nil
	}).Get("/{id}", func(c *Context) string { return fmt.Sprint(c.ModuleState) })
	original := httptest.NewRequest("GET", "/ok", nil)
	a := WithStateOverride(original, "m", nil)
	b := WithStateOverride(a, "m", "override")
	for i, r := range []*http.Request{a, b, original} {
		expectedHookState = []any{nil, "override", "factory"}[i]
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		want := []string{"<nil>", "override", "factory"}[i]
		if w.Code != 200 || w.Body.String() != want {
			t.Fatal(w.Body)
		}
	}
	for _, r := range []*http.Request{httptest.NewRequest("GET", "/", nil), httptest.NewRequest("POST", "/ok", nil)} {
		app.ServeHTTP(httptest.NewRecorder(), r)
	}
	if calls != 1 || hookCalls != 3 {
		t.Fatalf("factory/hook calls = %d/%d, want 1/3", calls, hookCalls)
	}
	expectPanicIs(t, ErrInvalidModule, func() { app.WithState(nil) })
}
func TestGoServiceBoundaryAndMiddlewareFailures(t *testing.T) {
	calls := 0
	app := New("/").Get("/", func(c *Context) string {
		calls++
		if c.Request.Context().Err() != context.Canceled {
			t.Error("cancellation lost")
		}
		return "ok"
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
	for _, code := range []int{200, 403, 503} {
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if code != 200 {
				w.WriteHeader(code)
				return
			}
			app.Clone().ServeHTTP(w, r)
		})
		w := httptest.NewRecorder()
		next.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatal(w.Code)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestCatalogDeclarationValidation(t *testing.T) {
	f := func() (*Nancy, error) { return New("/"), nil }
	e := func(n *Nancy) (*Nancy, error) { return n, nil }
	c := NewCatalog().Module("m", f).Extension("e", e)
	expectPanicIs(t, ErrDuplicateModule, func() { c.Module("m", f) })
	expectPanicIs(t, ErrInvalidRegistration, func() { c.Extension("e", e) })
	expectPanicIs(t, ErrInvalidRegistration, func() { c.Module("nil", nil) })
	expectPanicIs(t, ErrInvalidRegistration, func() { c.Extension("nil", nil) })
	expectPanicIs(t, ErrInvalidRegistration, func() { c.ReplaceModule("unknown", f) })
	expectPanicIs(t, ErrInvalidRegistration, func() { c.ReplaceExtension("unknown", e) })
	expectPanicIs(t, ErrInvalidModule, func() { c.Module("bad id", f) })
	app, err := c.Build(New("/"))
	if err != nil || len(app.Modules()) != 2 {
		t.Fatal(err)
	}
}

func TestNestedModuleLocalUpdatesEarlierAndFuture(t *testing.T) {
	calls := map[string]int{}
	factory := func(value string) StateFactory {
		return func(*Context) (any, error) { calls[value]++; return value, nil }
	}
	handler := func(c *Context) string { return c.Route.ModuleID + ":" + fmt.Sprint(c.ModuleState) }
	child := New("/child").WithID("child").WithState(factory("child-state")).Get("/", handler)
	earlier := New("/local").WithID("old").WithState(factory("old-state")).Get("/earlier", handler).Include(child)
	updated := earlier.WithID("new").WithState(factory("new-state")).Get("/future", handler)
	app := New("/").WithID("root").Include(New("/middle").WithID("middle").Include(updated))
	for _, test := range []struct {
		app        *Nancy
		path, want string
	}{{app, "/local/earlier", "new:new-state"}, {app, "/local/future", "new:new-state"}, {app, "/child/", "child:child-state"}, {earlier, "/local/earlier", "old:old-state"}, {earlier, "/child/", "child:child-state"}} {
		w := httptest.NewRecorder()
		test.app.ServeHTTP(w, httptest.NewRequest("GET", test.path, nil))
		if w.Code != 200 || w.Body.String() != test.want {
			t.Fatalf("%s: %d %q, want %q", test.path, w.Code, w.Body.String(), test.want)
		}
	}
	if calls["new-state"] != 2 || calls["old-state"] != 1 || calls["child-state"] != 2 {
		t.Fatal(calls)
	}
	if len(app.Modules()) != 4 || earlier.ID() != "old" || len(earlier.Routes()) != 2 {
		t.Fatal("snapshot/nested declarations changed")
	}
	expectPanicIs(t, ErrDuplicateModule, func() { app.Include(New("/empty").WithID("child")) })
}
