package nancygx

import (
	"net/http/httptest"
	"testing"
)

func TestConditionalSelection(t *testing.T) {
	app := New("/").Get("/{id}", func() string { return "fallback" }).Get("/{id}", func() string { return "chosen" }, When(func(c *Context) (bool, error) { return c.Params["id"] == "yes", nil }))
	for path, want := range map[string]string{"/yes": "chosen", "/no": "fallback"} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || w.Body.String() != want {
			t.Fatalf("%s: %d %q", path, w.Code, w.Body.String())
		}
	}
}
func TestOwnerTieRootFirst(t *testing.T) {
	app := New("/").WithRouting(RoutingConfig{AllowOverlaps: true}).Include(New("/").Get("/{x}", func() string { return "included" })).Get("/{x}", func() string { return "root" })
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "/x", nil))
	if w.Body.String() != "root" {
		t.Fatal(w.Body.String())
	}
}
func TestDirectMatchRanks(t *testing.T) {
	for _, tt := range []struct {
		pattern, path string
		length, score int
	}{{"/", "/", 0, 0}, {"/a", "/a", 1, 10000}, {"/{x?}", "/", 0, 0}, {"/{x?d}", "/", 0, 0}, {"/{x*}", "/a/b", 1, 0}, {"/{x}.html", "/a.html", 1, 100}, {"/(a)", "/a", 1, 1000}, {"/^(a/b)$", "/a/b", 1, 100}, {"/{x:int}", "/1", 1, 2000}} {
		r := httptest.NewRequest("GET", tt.path, nil)
		p, _ := requestPath(r)
		m, ok, err := compileConstraints(tt.pattern, New("/").constraintRegistry()).match(p)
		if !ok || err != nil || m.length != tt.length || m.score != tt.score {
			t.Fatalf("%s: %+v %v %v", tt.pattern, m, ok, err)
		}
	}
}

func TestRoutingMethodConditionsAndCache(t *testing.T) {
	calls := 0
	app := New("/").Get("/x", func() string { return "get" }, When(func(*Context) (bool, error) { calls++; return false, nil })).Post("/x", func() string { return "post" })
	for method, status := range map[string]int{"GET": 404, "OPTIONS": 200, "DELETE": 405} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest(method, "/x", nil))
		if w.Code != status {
			t.Fatal(method, w.Code)
		}
		if method != "GET" && w.Header().Get("Allow") != "GET, POST" {
			t.Fatal(w.Header())
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	strict := New("/").Get("/Case", func() string { return "strict" })
	fold := strict.WithRouting(RoutingConfig{IgnoreCase: true})
	for _, v := range []struct {
		app  *Nancy
		want int
	}{{strict, 404}, {fold, 200}} {
		w := httptest.NewRecorder()
		v.app.ServeHTTP(w, httptest.NewRequest("GET", "/case", nil))
		if w.Code != v.want {
			t.Fatal(w.Code)
		}
	}
}
func TestMatcherOwnershipAndValidation(t *testing.T) {
	app := New("/").Get("/{x}", func(c *Context) string { return c.Params["x"] }).WithMatcher(func(_ *Context, _ Route, next MatchNext) (RouteMatch, bool, error) {
		a, _, _ := next()
		b, ok, err := next()
		a.Params["x"] = "bad"
		a.Values["x"] = "bad"
		return b, ok, err
	})
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "/good", nil))
	if w.Body.String() != "good" {
		t.Fatal(w.Body)
	}
	for _, m := range []RouteMatch{{Length: -1}, {Score: 2560001}, {Params: map[string]string{"x": "v"}}, {Params: map[string]string{"x": "v"}, Values: Dictionary{"x": "other"}}, {Params: map[string]string{"": "v"}, Values: Dictionary{"": "v"}}} {
		bad := app.WithMatcher(func(*Context, Route, MatchNext) (RouteMatch, bool, error) { return m, true, nil })
		w := httptest.NewRecorder()
		bad.ServeHTTP(w, httptest.NewRequest("GET", "/good", nil))
		if w.Code != 500 || w.Body.Len() != 0 {
			t.Fatal(w.Code, w.Body)
		}
	}
}

func TestOwnerOrderingTransitiveAndSnapshots(t *testing.T) {
	base := New("/").WithRouting(RoutingConfig{AllowOverlaps: true})
	first := New("/").Get("/{a}", func() string { return "first" })
	second := New("/").Get("/{b}", func() string { return "second" })
	for i := 0; i < 3; i++ {
		app := base.Include(first, second).Get("/{c}", func() string { return "root1" }).Get("/{d}", func() string { return "root2" })
		path, _ := requestPath(httptest.NewRequest("GET", "/x", nil))
		candidates, err := app.candidates(httptest.NewRequest("GET", "/x", nil), "GET", path)
		if err != nil || len(candidates) != 4 {
			t.Fatal(candidates, err)
		}
		want := []string{"/{d}", "/{c}", "/{a}", "/{b}"}
		for j, c := range candidates {
			if app.routes[c.entry.index].Path != want[j] {
				t.Fatal(j, c)
			}
		}
	}
	app := base.Include(first.WithRouting(RoutingConfig{AllowOverlaps: true}).Get("/{later}", func() string { return "later" }))
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "/x", nil))
	if w.Body.String() != "later" {
		t.Fatal(w.Body)
	}
}
func TestRoutingConfigConflictAndCopies(t *testing.T) {
	app := New("/").WithRouting(RoutingConfig{AllowOverlaps: true}).Get("/{a}", func() string { return "a" }).Get("/{b}", func() string { return "b" })
	c := app.RouteConflicts()
	if len(c) != 1 {
		t.Fatal(c)
	}
	c[0].Reason = "mutated"
	if app.RouteConflicts()[0].Reason == "mutated" {
		t.Fatal("leak")
	}
	defer func() {
		if recover() == nil {
			t.Error("strict transition allowed conflicts")
		}
	}()
	app.WithRouting(RoutingConfig{})
}

func TestConcurrentConfiguredApps(t *testing.T) {
	strict := New("/").Get("/Case/{x}", func(c *Context) string { return c.Params["x"] })
	fold := strict.WithRouting(RoutingConfig{IgnoreCase: true})
	done := make(chan bool, 40)
	for i := 0; i < 20; i++ {
		for _, v := range []struct {
			app    *Nancy
			status int
			body   string
		}{{strict, 404, "Not found\n"}, {fold, 200, "value"}} {
			go func(app *Nancy, status int, body string) {
				w := httptest.NewRecorder()
				app.ServeHTTP(w, httptest.NewRequest("GET", "/case/value", nil))
				done <- w.Code == status && w.Body.String() == body
			}(v.app, v.status, v.body)
		}
	}
	for i := 0; i < 40; i++ {
		if !<-done {
			t.Fatal("cross-application routing leak")
		}
	}
}
func TestMalformedBeforeRoutingCallbacks(t *testing.T) {
	calls := 0
	app := New("/").Get("/x", func() string { return "bad" }, When(func(*Context) (bool, error) { calls++; return true, nil })).WithMatcher(func(_ *Context, _ Route, next MatchNext) (RouteMatch, bool, error) { calls++; return next() }).WithResolver(func(*Context, []RouteCandidate) (int, error) { calls++; return 0, nil })
	for _, uri := range []string{"/%zz", "/%FF"} {
		r := httptest.NewRequest("GET", "/x", nil)
		r.RequestURI = uri
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		if w.Code != 400 {
			t.Fatal(w.Code)
		}
	}
	if calls != 0 {
		t.Fatal(calls)
	}
}
