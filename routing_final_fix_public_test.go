package nancygx_test

import (
	"errors"
	"fmt"
	n "github.com/kunjee17/nancygx"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFinalLiteralPolicy(t *testing.T) {
	for _, fold := range []bool{false, true} {
		for _, before := range []bool{false, true} {
			for _, tc := range []struct {
				pattern, path, value string
				status               int
			}{
				{"/file({x})", "/file(abc)", "abc", 200}, {"/file({x})", "/file%28abc%29", "abc", 200},
				{"/pre+abc", "/pre+abc", "", 404}, {"/pre+abc", "/pre%2Babc", "", 200},
				{"/pre+{x}", "/pre+abc", "", 404}, {"/pre+{x}", "/pre%2Babc", "abc", 200},
				{"/pre+{x}", "/pre%2Ba+b", "a b", 200}, {"/pre+{x}", "/pre%2Ba%2Bb", "a+b", 200},
				{"/f[^{x}$]|end", "/f%5B%5Eabc$%5D%7Cend", "abc", 200},
				{"/f[^{x}$]|end", "/fabcend", "", 404},
				{"/é({x:int})", "/%C3%A9%2812%29", "12", 200},
			} {
				t.Run(fmt.Sprintf("%v/%v/%s/%s", fold, before, tc.pattern, tc.path), func(t *testing.T) {
					config := n.RoutingConfig{PathPolicy: n.NancyPath, IgnoreCase: fold}
					app := n.New("/")
					if before {
						app = app.WithRouting(config)
					}
					calls := 0
					app = app.Get(tc.pattern, func(c *n.Context) string {
						calls++
						if c.Request.RequestURI != tc.path {
							t.Errorf("URI=%q", c.Request.RequestURI)
						}
						if tc.value != "" {
							if len(c.Params) != 1 || c.Params["x"] != tc.value || len(c.RouteValues) != 1 {
								t.Errorf("captures=%#v %#v", c.Params, c.RouteValues)
							}
							if tc.pattern == "/é({x:int})" {
								if c.RouteValues["x"] != int32(12) {
									t.Errorf("typed=%#v", c.RouteValues)
								}
							} else if c.RouteValues["x"] != tc.value {
								t.Errorf("value=%#v", c.RouteValues)
							}
						} else if len(c.Params) != 0 || len(c.RouteValues) != 0 {
							t.Error("unexpected captures")
						}
						return "ok"
					})
					if !before {
						app = app.WithRouting(config)
					}
					status, body := responseFor(t, app, tc.path)
					if status != tc.status || (status == 200 && body != "ok") || (status == 404 && calls != 0) {
						t.Fatalf("%d %q calls=%d", status, body, calls)
					}
				})
			}
		}
	}
}

func TestFinalRoutingCallbackFailures(t *testing.T) {
	for _, api := range []string{"matcher", "resolver", "predicate"} {
		for _, mode := range []string{"returnAbort", "panicAbort", "error", "panic", "wrapped"} {
			methods := []string{"GET"}
			if api == "matcher" {
				methods = append(methods, "DELETE", "OPTIONS")
			}
			for _, method := range methods {
				t.Run(api+"/"+mode+"/"+method, func(t *testing.T) {
					failure := func() error {
						switch mode {
						case "panicAbort":
							panic(http.ErrAbortHandler)
						case "returnAbort":
							return http.ErrAbortHandler
						case "panic":
							panic("secret")
						case "wrapped":
							return fmt.Errorf("wrapped: %w", http.ErrAbortHandler)
						default:
							return errors.New("secret")
						}
					}
					calls, callbacks := 0, 0
					app := n.New("/").WithState(func(*n.Context) (any, error) { calls++; return nil, nil }).Before(func(*n.Context) *n.Response { calls++; return nil })
					handler := func() string { calls++; return "bad" }
					switch api {
					case "matcher":
						app = app.Get("/x", handler).WithMatcher(func(*n.Context, n.Route, n.MatchNext) (n.RouteMatch, bool, error) {
							callbacks++
							return n.RouteMatch{}, false, failure()
						})
					case "resolver":
						app = app.Get("/x", handler).WithResolver(func(*n.Context, []n.RouteCandidate) (int, error) { callbacks++; return 0, failure() })
					case "predicate":
						app = app.Get("/x", handler, n.When(func(*n.Context) (bool, error) { callbacks++; return false, failure() }))
					}
					w := httptest.NewRecorder()
					var caught any
					func() {
						defer func() { caught = recover() }()
						app.ServeHTTP(w, httptest.NewRequest(method, "/x", nil))
					}()
					abort := mode == "returnAbort" || mode == "panicAbort"
					if abort {
						if caught != http.ErrAbortHandler {
							t.Errorf("abort=%v", caught)
						}
					} else if caught != nil || w.Code != 500 || w.Body.Len() != 0 {
						t.Errorf("panic=%v status=%d body=%q", caught, w.Code, w.Body.String())
					}
					if calls != 0 || callbacks != 1 {
						t.Errorf("state/hooks/handler=%d callbacks=%d", calls, callbacks)
					}
				})
			}
		}
	}
}
