package nancygx

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
)

type pipelineUnwrapper struct{ http.ResponseWriter }

func (w pipelineUnwrapper) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func TestPipelineNativeCapabilities(t *testing.T) {
	done := make(chan struct{})
	var mu sync.Mutex
	var failures []string
	fail := func(s string) { mu.Lock(); failures = append(failures, s); mu.Unlock() }
	app := New("/").Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer close(done)
			if _, ok := w.(http.Flusher); !ok {
				fail("missing native flush")
			}
			if _, ok := w.(http.Hijacker); !ok {
				fail("missing native hijack")
			}
			if p, ok := w.(http.Pusher); ok {
				if e := p.Push("/other", nil); e != nil && !errors.Is(e, http.ErrNotSupported) {
					fail(e.Error())
				}
			}
			next.ServeHTTP(pipelineUnwrapper{w}, r)
			ctrl := http.NewResponseController(pipelineUnwrapper{w})
			if e := ctrl.Flush(); e != nil {
				fail(e.Error())
			}
			conn, _, e := ctrl.Hijack()
			if e != nil {
				fail(e.Error())
			} else {
				conn.Close()
			}
		})
	}).Get("/", func() string { return "native" })
	server := httptest.NewServer(app)
	defer server.Close()
	resp, e := server.Client().Get(server.URL)
	if e != nil {
		t.Fatal(e)
	}
	data, e := io.ReadAll(resp.Body)
	resp.Body.Close()
	if e != nil || string(data) != "native" {
		t.Fatal(string(data), e)
	}
	<-done
	server.CloseClientConnections()
	mu.Lock()
	defer mu.Unlock()
	if len(failures) > 0 {
		t.Fatal(failures)
	}
}
func TestPipelineUnselectedAndHostBypass(t *testing.T) {
	for _, method := range []string{"POST", "OPTIONS"} {
		before, after, state := 0, 0, 0
		n := New("/").WithApplicationPipelines(Pipelines{Before: Pipeline[BeforeHandler]{}.Add("b", func(*Context) (*Response, error) { before++; return nil, nil }), After: Pipeline[AfterHandler]{}.Add("a", func(*Context) error { after++; return nil })}).WithState(func(*Context) (any, error) { state++; return nil, nil }).Get("/", func() string { return "ok" })
		w := dispatchPipeline(n, method, "/")
		if before != 1 || after != 1 || state != 0 {
			t.Fatal(before, after, state)
		}
		if method == "POST" && w.Code != 405 || method == "OPTIONS" && w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	touched := false
	n := New("/").WithRequestStartup("never", func(*Context) error { touched = true; return nil })
	host := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/static" {
			w.Write([]byte("static"))
			return
		}
		n.ServeHTTP(w, r)
	})
	w := dispatchPipeline(host, "GET", "/static")
	if touched || w.Body.String() != "static" {
		t.Fatal(touched, w.Body.String())
	}
}
func TestPipelineImportsAndStatusRegistry(t *testing.T) {
	var events []string
	hook := func(s string) BeforeHandler {
		return func(*Context) (*Response, error) { events = append(events, s); return nil, nil }
	}
	p := Pipelines{Before: Pipeline[BeforeHandler]{}.Add("shared", hook("base"))}
	module := New("/m").WithApplicationPipelines(Pipelines{Before: Pipeline[BeforeHandler]{}.Add("unique", hook("unique")).Add("shared", hook("module"))}).Get("/", func() string { return "ok" })
	base := New("/").WithApplicationPipelines(p)
	combined := base.Include(module)
	dispatchPipeline(combined, "GET", "/m/")
	if !reflect.DeepEqual(events, []string{"unique", "module"}) {
		t.Fatal(events)
	}
	events = nil
	dispatchPipeline(base, "GET", "/")
	if !reflect.DeepEqual(events, []string{"base"}) {
		t.Fatal(events)
	}
	first := StatusCodeHandler(func(*Context) (*Response, error) { r := Text("first"); return &r, nil })
	second := StatusCodeHandler(func(*Context) (*Response, error) { r := Text("second"); return &r, nil })
	a := New("/").WithStatusCodeHandler("x", first)
	b := a.ReplaceStatusCodeHandler("x", second)
	if dispatchPipeline(a, "GET", "/").Body.String() != "first" || dispatchPipeline(b, "GET", "/").Body.String() != "second" || dispatchPipeline(b.RemoveStatusCodeHandler("x"), "GET", "/").Code != 404 {
		t.Fatal("status snapshots")
	}
	for _, fn := range []func(){func() { a.WithStatusCodeHandler("x", second) }, func() { a.ReplaceStatusCodeHandler("absent", second) }, func() { a.WithStatusCodeHandler("nil", nil) }, func() { a.Include(New("/m").WithStatusCodeHandler("x", second)) }} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("expected registry panic")
				}
			}()
			fn()
		}()
	}
}
func TestPipelineCancellationAndBuildClosureIsolation(t *testing.T) {
	mw := func(next http.Handler) http.Handler {
		count := 0
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			count++
			w.Header().Set("X-Count", string(rune('0'+count)))
			next.ServeHTTP(w, r)
		})
	}
	n := New("/").Use(mw).Get("/", func(c *Context) string {
		if c.Request.Context().Err() != context.Canceled {
			t.Error("cancel lost")
		}
		return "ok"
	})
	a, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	b, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, app := range []*Application{a, b} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", "/", nil).WithContext(ctx))
		if w.Header().Get("X-Count") != "1" {
			t.Fatal("shared closure")
		}
	}
}

func TestPipelineCandidateItemsAndRoutingFailure(t *testing.T) {
	var base *Context
	n := New("/").WithRequestStartup("start", func(c *Context) error { base = c; c.Items["startup"] = true; return nil }).WithApplicationPipelines(Pipelines{Before: Pipeline[BeforeHandler]{}.Add("b", func(c *Context) (*Response, error) { c.Items["global"] = true; return nil, nil })}).Get("/", func() string { t.Fatal("rejected handler"); return "" }, When(func(c *Context) (bool, error) { c.Items["rejected"] = true; return false, nil })).Get("/", func(c *Context) string {
		if c != base || c.Items["startup"] != true || c.Items["global"] != true || c.Items["rejected"] != nil {
			t.Fatal("candidate isolation", c.Items)
		}
		return "ok"
	})
	if w := dispatchPipeline(n, "GET", "/"); w.Body.String() != "ok" {
		t.Fatal(w.Body.String())
	}
	count := 0
	boom := errors.New("routing cause")
	bad := New("/").WithApplicationPipelines(Pipelines{OnError: Pipeline[ErrorHandler]{}.Add("g", func(c *Context, e *ExecutionError) (*Response, error) {
		count++
		if e.Stage != StageRouting || !errors.Is(e, boom) {
			t.Fatal(e)
		}
		return nil, nil
	})}).Get("/", func() string { return "bad" }).WithMatcher(func(*Context, Route, MatchNext) (RouteMatch, bool, error) { return RouteMatch{}, false, boom })
	if w := dispatchPipeline(bad, "GET", "/"); w.Code != 500 || count != 1 {
		t.Fatal(w.Code, count)
	}
}

func TestPipelineMiddlewareBuildRollback(t *testing.T) {
	calls, closed := 0, 0
	n, e := New("/").ConfigureDependencies(WithDependency(Singleton, func(s *Scope) (*int, error) {
		v := 1
		s.DeferCleanup(func(context.Context) error { closed++; return nil })
		return &v, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	n = n.Use(func(next http.Handler) http.Handler {
		calls++
		if calls > 1 {
			return nil
		}
		return next
	}).Get("/", func() string { return "ok" })
	a, e := n.Build(context.Background())
	if a != nil || !errors.Is(e, ErrApplicationStartup) || closed != 1 {
		t.Fatal(a, e, closed)
	}
}
