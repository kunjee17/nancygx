package nancygx_test

import (
	"errors"
	n "github.com/kunjee17/nancygx"
	"net/http"
	"net/http/httptest"
	"testing"
)

func responseFor(t *testing.T, app *n.Nancy, path string) (int, string) {
	t.Helper()
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	return w.Code, w.Body.String()
}
func TestPublicRoutingCallbacks(t *testing.T) {
	app := n.New("/").Get("/real", func(c *n.Context) string { return c.Params["custom"] + c.ModuleState.(string) }).WithState(func(*n.Context) (any, error) { return " state", nil }).WithMatcher(func(c *n.Context, r n.Route, next n.MatchNext) (n.RouteMatch, bool, error) {
		if c.Request.URL.Path == "/custom" {
			return n.RouteMatch{Params: map[string]string{"custom": "capture"}, Values: n.Dictionary{"custom": "capture"}}, true, nil
		}
		return next()
	}).WithResolver(func(_ *n.Context, c []n.RouteCandidate) (int, error) { return 0, nil })
	if status, body := responseFor(t, app, "/custom"); status != 200 || body != "capture state" {
		t.Fatal(status, body)
	}
	for _, f := range []n.RouteResolver{func(*n.Context, []n.RouteCandidate) (int, error) { return 10, nil }, func(*n.Context, []n.RouteCandidate) (int, error) { return 0, errors.New("failure") }, func(*n.Context, []n.RouteCandidate) (int, error) { panic("failure") }} {
		if s, b := responseFor(t, app.WithResolver(f), "/custom"); s != 500 || b != "" {
			t.Fatal(s, b)
		}
	}
	if s, _ := responseFor(t, app.WithResolver(func(*n.Context, []n.RouteCandidate) (int, error) { return -1, nil }), "/custom"); s != 404 {
		t.Fatal(s)
	}
}
func TestRoutingPoliciesPublic(t *testing.T) {
	for _, tt := range []struct {
		pattern, path string
		config        n.RoutingConfig
		want          int
	}{{"/File.html", "/file.html", n.RoutingConfig{IgnoreCase: true}, 200}, {"/file.html", "/file%2Ehtml", n.RoutingConfig{IgnoreCase: true}, 404}, {"/Ä", "/ä", n.RoutingConfig{IgnoreCase: true}, 200}, {"/a/b", "//a%2Fb///", n.RoutingConfig{PathPolicy: n.NancyPath}, 200}, {"/a+b", "/a+b", n.RoutingConfig{PathPolicy: n.NancyPath}, 404}, {"/a", "/a/", n.RoutingConfig{}, 404}} {
		app := n.New("/").Get(tt.pattern, func() string { return "ok" }).WithRouting(tt.config)
		if status, _ := responseFor(t, app, tt.path); status != tt.want {
			t.Fatalf("%s %s: %d", tt.pattern, tt.path, status)
		}
	}
}
func TestPredicateErrorsAndIsolation(t *testing.T) {
	for _, f := range []n.RoutePredicate{func(*n.Context) (bool, error) { return false, errors.New("failure") }, func(*n.Context) (bool, error) { panic("failure") }} {
		app := n.New("/").Get("/x", func() string { return "bad" }, n.When(f))
		if status, b := responseFor(t, app, "/x"); status != 500 || b != "" {
			t.Fatal(status, b)
		}
	}
	app := n.New("/").Get("/{x}", func(c *n.Context) string {
		if len(c.Items) != 0 || c.Params["x"] != "x" {
			t.Fatal(c)
		}
		return "ok"
	}).Get("/{x}", func() string { return "bad" }, n.When(func(c *n.Context) (bool, error) { c.Items["leak"] = true; c.Params["x"] = "wrong"; return false, nil }))
	if s, b := responseFor(t, app, "/x"); s != 200 || b != "ok" {
		t.Fatal(s, b)
	}
	defer func() {
		if recover() != http.ErrAbortHandler {
			t.Error("Abort lost")
		}
	}()
	app.Get("/abort", func() string { return "bad" }, n.When(func(*n.Context) (bool, error) { panic(http.ErrAbortHandler) })).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/abort", nil))
}

func TestNancyCompositeOneDecode(t *testing.T) {
	app := n.New("/").Get("/{x}.txt", func(c *n.Context) string { return c.Params["x"] }).WithRouting(n.RoutingConfig{PathPolicy: n.NancyPath})
	if s, b := responseFor(t, app, "/a%252Fb.txt"); s != 200 || b != "a%2Fb" {
		t.Fatal(s, b)
	}
}

func TestNancyIgnoreCaseDecodesRequestOnce(t *testing.T) {
	for _, ignoreCase := range []bool{false, true} {
		config := n.RoutingConfig{PathPolicy: n.NancyPath, IgnoreCase: ignoreCase}
		app := n.New("/").Get("/{x}.txt", func(c *n.Context) string { return c.Params["x"] }).WithRouting(config)
		for _, tt := range []struct{ path, want string }{{"/a%25C3%25A4.txt", "a%C3%A4"}, {"/a%C3%A4.txt", "aä"}, {"/a%252Fb.txt", "a%2Fb"}} {
			if status, body := responseFor(t, app, tt.path); status != 200 || body != tt.want {
				t.Errorf("IgnoreCase=%v path=%s: %d %q want200 %q", ignoreCase, tt.path, status, body, tt.want)
			}
		}
		literal := n.New("/").Get("/aä", func() string { return "literal" }).WithRouting(config)
		if status, body := responseFor(t, literal, "/a%25C3%25A4"); status != 404 || body != "Not found\n" {
			t.Errorf("IgnoreCase=%v escaped percent alias: %d %q", ignoreCase, status, body)
		}
		if status, body := responseFor(t, literal, "/a%C3%A4"); status != 200 || body != "literal" {
			t.Errorf("IgnoreCase=%v Unicode literal: %d %q", ignoreCase, status, body)
		}
	}
}
func TestNestedIncludePreservesOwnerDeclarationOrder(t *testing.T) {
	config := n.RoutingConfig{AllowOverlaps: true}
	for _, named := range []bool{false, true} {
		b := n.New("/").WithRouting(config).Get("/{b}", func() string { return "B" })
		a := n.New("/").WithRouting(config)
		if named {
			b = b.WithID("B")
			a = a.WithID("A")
		}
		a = a.Include(b).Get("/{a}", func() string { return "A" })
		outer := n.New("/").WithRouting(config).Include(a)
		rebuilt := outer.Clone().WithRouting(config).Get("/unrelated/route", func() string { return "other" })
		renamed := a.Clone().WithID("renamed-A")
		for _, app := range []*n.Nancy{a, outer, rebuilt, n.New("/").WithRouting(config).Include(renamed)} {
			if status, body := responseFor(t, app, "/value"); status != 200 || body != "A" {
				t.Errorf("named=%v: %d %q want200 A", named, status, body)
			}
		}
		if named {
			modules := outer.Modules()
			if len(modules) != 3 || modules[1].ID != "A" || modules[2].ID != "B" {
				t.Fatal(modules)
			}
		}
	}
}
