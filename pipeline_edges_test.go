package nancygx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestPipelineOperationsBoundaries(t *testing.T) {
	f := AfterHandler(func(*Context) error { return nil })
	base := Pipeline[AfterHandler]{}.Add("a", f).Add("b", f).Add("c", f)
	names := func(p Pipeline[AfterHandler]) []string {
		var out []string
		for _, h := range p.items {
			out = append(out, h.name)
		}
		return out
	}
	for _, tc := range []struct {
		p    Pipeline[AfterHandler]
		want []string
	}{{base.Add("a", f), []string{"b", "c", "a"}}, {base.Prepend("c", f), []string{"c", "a", "b"}}, {base.InsertBefore("c", "a", f), []string{"b", "a", "c"}}, {base.InsertAfter("missing", "a", f), []string{"b", "c", "a"}}, {base.InsertBefore("missing", "b", f), []string{"b", "a", "c"}}, {base.InsertAfter("b", "b", f), []string{"a", "c", "b"}}, {base.Replace("b", f), []string{"a", "b", "c"}}, {base.Remove("b"), []string{"a", "c"}}, {base.Remove(""), []string{"a", "b", "c"}}} {
		if !reflect.DeepEqual(names(tc.p), tc.want) {
			t.Fatal(names(tc.p), tc.want)
		}
	}
	for _, fn := range []func(){func() { base.Add("", f) }, func() { base.Add("bad name", f) }, func() { base.Add(strings.Repeat("x", 257), f) }, func() { base.Add("x", nil) }, func() { base.Replace("missing", f) }, func() { base.Replace("a", nil) }, func() { New("/").Use(nil) }, func() { New("/").Use(func(http.Handler) http.Handler { return nil }) }} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("expected panic")
				}
			}()
			fn()
		}()
	}
}
func TestPipelineModuleRecoveryAndFallback(t *testing.T) {
	for _, mode := range []string{"handled", "declined", "failed"} {
		t.Run(mode, func(t *testing.T) {
			after := 0
			global := 0
			boom := errors.New("secret")
			n := New("/").WithModulePipelines(Pipelines{OnError: Pipeline[ErrorHandler]{}.Add("m", func(*Context, *ExecutionError) (*Response, error) {
				switch mode {
				case "handled":
					r := Text("handled")
					return &r, nil
				case "failed":
					return nil, boom
				}
				return nil, nil
			})}).WithApplicationPipelines(Pipelines{After: Pipeline[AfterHandler]{}.Add("a", func(*Context) error { after++; return nil }), OnError: Pipeline[ErrorHandler]{}.Add("g", func(*Context, *ExecutionError) (*Response, error) { global++; return nil, nil })}).Get("/", func() (string, error) { return "", boom })
			w := dispatchPipeline(n, "GET", "/")
			if mode == "handled" {
				if after != 1 || global != 0 || w.Body.String() != "handled" {
					t.Fatal(after, global, w.Body.String())
				}
			} else if after != 0 || global != 1 || w.Code != 500 || w.Body.Len() != 0 {
				t.Fatal(after, global, w.Code, w.Body.String())
			}
		})
	}
}
func TestPipelineNormalizationAndTracePolicy(t *testing.T) {
	calls := 0
	n := New("/").WithApplicationPipelines(Pipelines{OnError: Pipeline[ErrorHandler]{}.Add("g", func(*Context, *ExecutionError) (*Response, error) { calls++; r := Status(999); return &r, nil })}).Get("/", func() Response { return Status(999) })
	w := dispatchPipeline(n, "GET", "/")
	if calls != 1 || w.Code != 500 {
		t.Fatal(calls, w.Code)
	}
	for _, cfg := range []TracingConfig{{}, {Enabled: true}, {DisplayErrorTraces: true}, {Enabled: true, DisplayErrorTraces: true}} {
		app, e := New("/").Configure(WithConfig(cfg))
		if e != nil {
			t.Fatal(e)
		}
		app = app.Get("/", func() (string, error) { return "", errors.New("secret") })
		w := dispatchPipeline(app, "GET", "/")
		want := cfg.Enabled && cfg.DisplayErrorTraces
		if strings.Contains(w.Body.String(), "secret") != want {
			t.Fatal(cfg, w.Body.String())
		}
	}
}
func TestPipelineAbortAndNativePanicCleanup(t *testing.T) {
	for _, native := range []bool{false, true} {
		cleaned := 0
		n := New("/").WithRequestStartup("c", func(c *Context) error { return c.DeferCleanup(func(context.Context) error { cleaned++; return nil }) }).Get("/", func() string { panic(http.ErrAbortHandler) })
		if native {
			n = n.Use(func(http.Handler) http.Handler {
				return http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("native") })
			})
		}
		func() {
			defer func() {
				if recover() == nil {
					t.Error("panic lost")
				}
			}()
			dispatchPipeline(n, "GET", "/")
		}()
		if cleaned != 1 {
			t.Fatal(cleaned)
		}
	}
	n := New("/").WithRequestStartup("s", func(c *Context) error {
		return c.DeferCleanup(func(context.Context) error { panic(http.ErrAbortHandler) })
	}).Get("/", func() string { return "must not write" })
	w := httptest.NewRecorder()
	func() {
		defer func() {
			if recover() != http.ErrAbortHandler {
				t.Error("abort lost")
			}
		}()
		n.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	}()
	if w.Body.Len() != 0 {
		t.Fatal(w.Body.String())
	}
}

func TestPipelineDevelopmentPanicRedaction(t *testing.T) {
	n, e := New("/").Configure(WithConfig(TracingConfig{Enabled: true, DisplayErrorTraces: true}))
	if e != nil {
		t.Fatal(e)
	}
	n = n.Get("/", func() string { panic(errors.New("panic-secret")) })
	w := dispatchPipeline(n, "GET", "/")
	if strings.Contains(w.Body.String(), "panic-secret") || w.Code != 500 {
		t.Fatal(w.Code, w.Body.String())
	}
}
