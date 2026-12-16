package nancygx_test

import (
	"context"
	"errors"
	n "github.com/kunjee17/nancygx"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
)

func TestLifecycleConcurrentShutdownPublic(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var events []string
	one, two := errors.New("one"), errors.New("two")
	builder := n.New("/").WithStartup("init", func(_ context.Context, a *n.Application) error {
		a.DeferCleanup(func(context.Context) error { events = append(events, "close-one"); return one })
		return a.DeferCleanup(func(context.Context) error {
			events = append(events, "close-two")
			close(entered)
			<-release
			return two
		})
	})
	a, e := builder.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	results := make(chan error, 12)
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() { defer wg.Done(); results <- a.Shutdown(context.Background()) }()
	}
	<-entered
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 503 || w.Body.Len() != 0 {
		t.Fatal(w)
	}
	close(release)
	wg.Wait()
	close(results)
	var first error
	for e := range results {
		if !errors.Is(e, one) || !errors.Is(e, two) {
			t.Fatal(e)
		}
		if first == nil {
			first = e
		} else if e != first {
			t.Fatal("unstable aggregate error")
		}
	}
	if !reflect.DeepEqual(events, []string{"close-two", "close-one"}) {
		t.Fatal(events)
	}
	if e := a.Close(); e != first {
		t.Fatal("Close changed aggregate", e)
	}
}

func TestLifecycleNativeHostCancellationPublic(t *testing.T) {
	entered, handlerDone := make(chan struct{}), make(chan struct{})
	var events []string
	builder := n.New("/").WithStartup("init", func(_ context.Context, a *n.Application) error {
		return a.DeferCleanup(func(context.Context) error { events = append(events, "application-cleanup"); return nil })
	}).WithRequestStartup("request", func(c *n.Context) error {
		return c.DeferCleanup(func(context.Context) error { events = append(events, "request-cleanup"); return nil })
	}).Get("/", func(c *n.Context) string {
		close(entered)
		<-c.Request.Context().Done()
		events = append(events, "handler-canceled")
		defer close(handlerDone)
		return "canceled"
	})
	a, e := builder.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(a)
	defer server.Close()
	type result struct {
		status int
		body   string
		err    error
	}
	clientDone := make(chan result, 1)
	go func() {
		r, e := server.Client().Get(server.URL)
		if e != nil {
			clientDone <- result{err: e}
			return
		}
		defer r.Body.Close()
		b, e := io.ReadAll(r.Body)
		clientDone <- result{r.StatusCode, string(b), e}
	}()
	<-entered
	if e := a.Close(); e != nil {
		t.Fatal(e)
	}
	<-handlerDone
	got := <-clientDone
	if got.err != nil || got.status != 200 || got.body != "canceled" {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(events, []string{"handler-canceled", "request-cleanup", "application-cleanup"}) {
		t.Fatal(events)
	}
}

type lifecycleConfig struct{ Validations *int }

func (c lifecycleConfig) ValidateConfiguration() error { *c.Validations++; return nil }
func TestLifecycleCompiledFactoriesPublic(t *testing.T) {
	var validations, defaults, metadata, constraints int
	builder := n.New("/").WithID("module").WithConstraint("custom", func([]string) (n.RouteConstraint, error) {
		constraints++
		return func(s string) (any, bool, error) { return s, true, nil }, nil
	}).Get("/{value:custom}", func(c *n.Context) string {
		if _, e := n.Config[lifecycleConfig](c); e != nil {
			t.Error(e)
		}
		return "ok"
	}, n.Named("read"))
	builder = builder.WithMetadataModule(n.MetadataModule{ModuleID: "module", Routes: map[string]n.MetadataFactory{"read": func(n.Route) (any, error) { metadata++; return 9, nil }}})
	builder, e := builder.Configure(n.WithConfig(lifecycleConfig{&validations}), n.WithConfigDefault(func() (string, error) { defaults++; return "default", nil }))
	if e != nil {
		t.Fatal(e)
	}
	before := []int{validations, defaults, metadata, constraints}
	if !reflect.DeepEqual(before, []int{1, 1, 1, 1}) {
		t.Fatal(before)
	}
	for range 2 {
		cloned := builder.Clone()
		cloned.ID()
		cloned.Prefix()
		cloned.Routes()
		cloned.Modules()
		cloned.Routing()
		n.Config[lifecycleConfig](cloned)
		n.Config[string](cloned)
		a, e := cloned.Build(context.Background())
		if e != nil {
			t.Fatal(e)
		}
		if _, e := n.Config[string](a); e != nil {
			t.Fatal(e)
		}
		for range 2 {
			w := httptest.NewRecorder()
			a.ServeHTTP(w, httptest.NewRequest("GET", "/item", nil))
			if w.Code != 200 || w.Body.String() != "ok" {
				t.Fatal(w)
			}
		}
		if e := a.Close(); e != nil {
			t.Fatal(e)
		}
	}
	if got := []int{validations, defaults, metadata, constraints}; !reflect.DeepEqual(got, before) {
		t.Fatal(got, before)
	}
}

func TestLifecycleCandidateContextPublic(t *testing.T) {
	var retained *n.Context
	var events []string
	check := func(c *n.Context) {
		t.Helper()
		if c.RawURI() != "/item?original=1" || c.RawQuery() != "original=1" || c.Items["base"] != "startup" || c.Items["rejected"] != nil {
			t.Errorf("candidate metadata %s %s %#v", c.RawURI(), c.RawQuery(), c.Items)
		}
		if v, e := n.Config[int](c); e != nil || v != 42 {
			t.Error(v, e)
		}
	}
	builder := n.New("/").WithRequestStartup("init", func(c *n.Context) error {
		retained = c
		c.Items["base"] = "startup"
		c.Request.RequestURI = "/mutated?bad=2"
		c.Request.URL.RawQuery = "bad=2"
		return c.DeferCleanup(func(context.Context) error { events = append(events, "startup-cleanup"); return nil })
	}).WithRequestTeardown("end", func(c *n.Context) error {
		if c != retained || c.Response == nil || c.Response.StatusCode != 200 || string(c.Response.Body) != "ok" || c.Items["selected"] != true {
			t.Error("teardown identity/response/selected", c)
		}
		events = append(events, "teardown")
		return nil
	})
	builder = builder.WithMatcher(func(c *n.Context, _ n.Route, next n.MatchNext) (n.RouteMatch, bool, error) {
		check(c)
		if e := c.DeferCleanup(func(context.Context) error { events = append(events, "matcher-cleanup"); return nil }); e != nil {
			t.Error(e)
		}
		return next()
	}).WithResolver(func(c *n.Context, candidates []n.RouteCandidate) (int, error) {
		check(c)
		if e := c.DeferCleanup(func(context.Context) error { events = append(events, "resolver-cleanup"); return nil }); e != nil {
			t.Error(e)
		}
		for i, candidate := range candidates {
			if candidate.Route.Path == "/{first}" {
				return i, nil
			}
		}
		return 0, nil
	})
	builder = builder.Get("/{first}", func() string { t.Error("rejected handler"); return "bad" }, n.When(func(c *n.Context) (bool, error) {
		check(c)
		c.Items["rejected"] = true
		events = append(events, "reject")
		c.DeferCleanup(func(context.Context) error { events = append(events, "rejected-cleanup"); return nil })
		return false, nil
	})).Get("/{second}", func(c *n.Context) string {
		check(c)
		if c != retained || c.Items["selected"] != true {
			t.Error("handler context identity/selected")
		}
		events = append(events, "handler")
		return "ok"
	}, n.When(func(c *n.Context) (bool, error) {
		check(c)
		c.Items["selected"] = true
		events = append(events, "select")
		return true, c.DeferCleanup(func(context.Context) error { events = append(events, "selected-cleanup"); return nil })
	}))
	builder, e := builder.Configure(n.WithConfig(42))
	if e != nil {
		t.Fatal(e)
	}
	w := httptest.NewRecorder()
	builder.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/item?original=1", nil))
	if w.Code != 200 || w.Body.String() != "ok" {
		t.Fatal(w)
	}
	want := []string{"reject", "select", "handler", "teardown", "selected-cleanup", "resolver-cleanup", "rejected-cleanup", "resolver-cleanup", "matcher-cleanup", "matcher-cleanup", "startup-cleanup"}
	if !reflect.DeepEqual(events, want) {
		t.Fatal(events, want)
	}
}

func TestLifecycleTeardownAbortPublic(t *testing.T) {
	for _, panicked := range []bool{false, true} {
		t.Run(map[bool]string{false: "returned", true: "panicked"}[panicked], func(t *testing.T) {
			var events []string
			var retained *n.Context
			fault := errors.New("cleanup fault")
			builder := n.New("/").WithRequestStartup("init", func(c *n.Context) error {
				retained = c
				c.DeferCleanup(func(context.Context) error { events = append(events, "cleanup-first"); return nil })
				return c.DeferCleanup(func(context.Context) error { events = append(events, "cleanup-last"); return fault })
			}).WithRequestTeardown("first", func(*n.Context) error { events = append(events, "teardown-first"); return nil }).WithRequestTeardown("abort", func(*n.Context) error {
				events = append(events, "teardown-abort")
				if panicked {
					panic(http.ErrAbortHandler)
				}
				return http.ErrAbortHandler
			}).WithRequestTeardown("last", func(*n.Context) error { events = append(events, "teardown-last"); return fault }).Get("/", func() string { events = append(events, "handler"); return "intentional" })
			w := httptest.NewRecorder()
			func() {
				defer func() {
					if p := recover(); p != http.ErrAbortHandler {
						t.Errorf("native abort lost: %v", p)
					}
				}()
				builder.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
			}()
			want := []string{"handler", "teardown-last", "teardown-abort", "teardown-first", "cleanup-last", "cleanup-first"}
			if !reflect.DeepEqual(events, want) {
				t.Fatal(events)
			}
			if w.Body.Len() != 0 || len(w.Header()) != 0 || w.Flushed {
				t.Fatalf("transport touched: %#v", w)
			}
			errs := retained.CleanupErrors()
			if len(errs) != 2 || !errors.Is(errs[0], fault) || !errors.Is(errs[1], fault) {
				t.Fatal(errs)
			}
			if retained.Response == nil || string(retained.Response.Body) != "intentional" {
				t.Fatal("materialized response lost")
			}
		})
	}
}
