package nancygx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func dispatchPipeline(n http.Handler, method, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	n.ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w
}
func TestPipelineTrace(t *testing.T) {
	for _, path := range []string{"/", "/missing"} {
		t.Run(path, func(t *testing.T) {
			var events []string
			var first *Context
			add := func(s string) { events = append(events, s) }
			before := func(s string) BeforeHandler {
				return func(c *Context) (*Response, error) {
					add(s)
					if first == nil {
						first = c
					} else if first != c {
						t.Error("context identity")
					}
					return nil, nil
				}
			}
			after := func(s string) AfterHandler {
				return func(c *Context) error {
					add(s)
					if c != first {
						t.Error("after context identity")
					}
					return nil
				}
			}
			mw := func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { add("mw-before"); next.ServeHTTP(w, r); add("mw-after") })
			}
			n := New("/").WithRequestStartup("start", func(c *Context) error {
				first = c
				add("startup")
				c.DeferCleanup(func(context.Context) error { add("cleanup"); return nil })
				return nil
			}).WithRequestTeardown("end", func(*Context) error { add("teardown"); return nil }).WithApplicationPipelines(Pipelines{Before: Pipeline[BeforeHandler]{}.Add("g", before("global-before")), After: Pipeline[AfterHandler]{}.Add("g", after("global-after"))}).WithState(func(*Context) (any, error) { add("state"); return nil, nil }).Before(func(*Context) *Response { add("legacy"); return nil }).WithModulePipelines(Pipelines{Before: Pipeline[BeforeHandler]{}.Add("m", before("module-before")), After: Pipeline[AfterHandler]{}.Add("m", after("module-after"))}).Use(mw).Get("/", func() string { add("handler"); return "ok" }).WithStatusCodeHandler("status", func(*Context) (*Response, error) { add("status"); return nil, nil })
			w := dispatchPipeline(n, "GET", path)
			want := []string{"startup", "global-before", "mw-before", "state", "legacy", "module-before", "handler", "module-after", "global-after", "status", "teardown", "cleanup", "mw-after"}
			if path != "/" {
				want = []string{"startup", "global-before", "global-after", "status", "teardown", "cleanup"}
				if w.Code != 404 {
					t.Fatal(w.Code)
				}
			}
			if !reflect.DeepEqual(events, want) {
				t.Fatalf("%v want %v", events, want)
			}
		})
	}
}
func TestPipelineHaltAndErrors(t *testing.T) {
	boom := errors.New("secret-error")
	for _, stage := range []ExecutionStage{StageApplicationBefore, StageModuleBefore, StageHandler, StageModuleAfter, StageApplicationAfter, StageModuleState, StageRequestStartup} {
		t.Run(string(stage), func(t *testing.T) {
			var seen *ExecutionError
			globalAfter := 0
			b := BeforeHandler(func(*Context) (*Response, error) { return nil, boom })
			a := AfterHandler(func(*Context) error { return boom })
			gp := Pipelines{After: Pipeline[AfterHandler]{}.Add("count", func(*Context) error { globalAfter++; return nil }), OnError: Pipeline[ErrorHandler]{}.Add("recover", func(c *Context, e *ExecutionError) (*Response, error) {
				seen = e
				r := Text("recovered").WithStatus(502)
				return &r, nil
			})}
			mp := Pipelines{}
			n := New("/")
			switch stage {
			case StageApplicationBefore:
				gp.Before = gp.Before.Add("fail", b)
			case StageModuleBefore:
				mp.Before = mp.Before.Add("fail", b)
			case StageModuleAfter:
				mp.After = mp.After.Add("fail", a)
			case StageApplicationAfter:
				gp.After = gp.After.Add("fail", a)
			case StageModuleState:
				n = n.WithState(func(*Context) (any, error) { return nil, boom })
			case StageRequestStartup:
				n = n.WithRequestStartup("fail", func(*Context) error { return boom })
			}
			n = n.WithApplicationPipelines(gp).WithModulePipelines(mp).Get("/", func() (string, error) {
				if stage == StageHandler {
					return "", boom
				}
				return "ok", nil
			})
			w := dispatchPipeline(n, "GET", "/")
			if w.Code != 502 || w.Body.String() != "recovered" || seen == nil || seen.Stage != stage || !errors.Is(seen, boom) {
				t.Fatalf("%d %q %#v", w.Code, w.Body.String(), seen)
			}
		})
	}
	for _, module := range []bool{false, true} {
		count := 0
		after := 0
		p := Pipelines{Before: Pipeline[BeforeHandler]{}.Add("halt", func(*Context) (*Response, error) { r := Text("halt"); return &r, nil }), After: Pipeline[AfterHandler]{}.Add("after", func(*Context) error { after++; return nil })}
		n := New("/")
		if module {
			n = n.WithModulePipelines(p)
		} else {
			n = n.WithApplicationPipelines(p)
		}
		n = n.Get("/", func() string { count++; return "bad" })
		w := dispatchPipeline(n, "GET", "/")
		if count != 0 || after != 1 || w.Body.String() != "halt" {
			t.Fatal(count, after, w.Body.String())
		}
	}
}
func TestPipelineStatusBounded(t *testing.T) {
	for _, code := range []int{404, 405, 500} {
		n := New("/").Get("/", func() Response { return Text("intentional").WithStatus(code) })
		if w := dispatchPipeline(n, "GET", "/"); w.Body.String() != "intentional" {
			t.Fatal(w.Body.String())
		}
		n = n.WithStatusCodeHandler("custom", func(c *Context) (*Response, error) {
			if c.Response.StatusCode != code {
				t.Fatal(c.Response.StatusCode)
			}
			r := Text("custom").WithStatus(code)
			return &r, nil
		})
		if w := dispatchPipeline(n, "GET", "/"); w.Body.String() != "custom" {
			t.Fatal(w.Body.String())
		}
	}
	calls := 0
	n := New("/").WithApplicationPipelines(Pipelines{OnError: Pipeline[ErrorHandler]{}.Add("error", func(*Context, *ExecutionError) (*Response, error) { calls++; return nil, errors.New("secret") })}).WithStatusCodeHandler("status", func(*Context) (*Response, error) { calls++; return nil, errors.New("secret") }).Get("/", func() (string, error) { return "", errors.New("secret") })
	w := dispatchPipeline(n, "GET", "/")
	if w.Code != 500 || w.Body.Len() != 0 || calls != 2 {
		t.Fatal(w.Code, w.Body.String(), calls)
	}
}
func TestPipelineMiddlewareOwnership(t *testing.T) {
	constructors := 0
	state := 0
	cleanup := 0
	type key struct{}
	mw := func(next http.Handler) http.Handler {
		constructors++
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := w.(http.Flusher); !ok {
				t.Error("real writer lost flusher")
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), key{}, "value")))
		})
	}
	n := New("/").Use(mw).WithState(func(c *Context) (any, error) {
		state++
		if c.Request.Context().Value(key{}) != "value" {
			t.Error("context lost")
		}
		if c.scope.dependencies.Context().Value(key{}) != "value" {
			t.Error("scope context lost")
		}
		return nil, nil
	}).Get("/", func() string { return "ok" })
	dispatchPipeline(n, "GET", "/")
	if constructors != 1 {
		t.Fatal(constructors)
	}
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
	dispatchPipeline(a, "GET", "/")
	dispatchPipeline(b, "GET", "/")
	if constructors != 3 || state != 3 {
		t.Fatal(constructors, state)
	}
	short := New("/").WithRequestStartup("start", func(c *Context) error { return c.DeferCleanup(func(context.Context) error { cleanup++; return nil }) }).Use(func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202) })
	}).WithState(func(*Context) (any, error) { t.Fatal("state after native halt"); return nil, nil }).Get("/", func() string { t.Fatal("handler after native halt"); return "" })
	w := dispatchPipeline(short, "GET", "/")
	if w.Code != 202 || cleanup != 1 {
		t.Fatal(w.Code, cleanup)
	}
}
func TestPipelineRewriteAndIsolation(t *testing.T) {
	var original string
	n := New("/").WithApplicationPipelines(Pipelines{Before: Pipeline[BeforeHandler]{}.Add("rewrite", func(c *Context) (*Response, error) {
		original = c.RawURI()
		c.Request.URL.Path = "/new"
		c.Items["before"] = true
		return nil, nil
	})}).Get("/new", func(c *Context) string {
		if c.Items["before"] != true {
			t.Error("items lost")
		}
		return c.RawURI()
	})
	if w := dispatchPipeline(n, "GET", "/old?x=1"); w.Body.String() != original || original != "/old?x=1" {
		t.Fatal(w.Body.String(), original)
	}
	hit := 0
	module := New("/module").WithModulePipelines(Pipelines{Before: Pipeline[BeforeHandler]{}.Add("m", func(*Context) (*Response, error) { hit++; return nil, nil })}).Get("/", func() string { return "module" })
	parent := New("/").Include(module).WithModulePipelines(Pipelines{Before: Pipeline[BeforeHandler]{}.Add("parent", func(*Context) (*Response, error) { t.Fatal("parent leak"); return nil, nil })})
	dispatchPipeline(parent, "GET", "/module/")
	if hit != 1 {
		t.Fatal(hit)
	}
}
