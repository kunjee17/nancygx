package nancygx_test

import (
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"

	nancy "github.com/kunjee17/nancygx"
)

func TestIndependentModulesKeepTheirPrefixes(t *testing.T) {
	greetings := func() *nancy.Nancy {
		return nancy.New("/greetings").Get("/hello", func() string { return "Hello!" })
	}
	app := nancy.New("/parent").Get("/home", func() string { return "Parent" }).
		Include(greetings(), nancy.New("/health").Get("/ready", func() string { return "Ready" }))
	for path, want := range map[string]string{"/parent/home": "Parent", "/greetings/hello": "Hello!", "/health/ready": "Ready"} {
		response := request(app, "GET", path)
		if response.Code != 200 || response.Body.String() != want {
			t.Fatalf("%s: got %d %q", path, response.Code, response.Body.String())
		}
	}
	if response := request(app, "GET", "/parent/greetings/hello"); response.Code != 404 {
		t.Fatalf("included module was rebased: %d", response.Code)
	}
}

func TestLiteralPathsAreExactAndQueriesDoNotAffectMatching(t *testing.T) {
	app := nancy.New("/api/").Get("/", func() string { return "Index" }).Get("/hello", func() string { return "Hello" })
	for _, path := range []string{"/api/", "/api/hello", "/api/hello?name=Nancy"} {
		if response := request(app, "GET", path); response.Code != 200 {
			t.Fatalf("%s: got %d", path, response.Code)
		}
	}
	for _, path := range []string{"/api", "/api/hello/", "/api//hello", "/API/hello", "/api/./hello", "/api/%68ello"} {
		if response := request(app, "GET", path); response.Code != 404 {
			t.Fatalf("%s: got %d", path, response.Code)
		}
	}
	unicode := nancy.New("/").Get("/雪", func() string { return "snow" })
	if got := request(unicode, "GET", "/雪").Body.String(); got != "snow" {
		t.Fatalf("unicode literal = %q", got)
	}
}

func TestRegistrationDoesNotInvokeHandlersAndSnapshotsAreIsolated(t *testing.T) {
	var calls atomic.Uint64
	original := nancy.New("/").Get("/", func() string { return fmt.Sprint(calls.Add(1)) })
	extended := original.Get("/extra", func() string { return "Extra" })
	if calls.Load() != 0 {
		t.Fatal("handler invoked during registration")
	}
	if request(original, "GET", "/extra").Code != 404 || request(extended, "GET", "/extra").Body.String() != "Extra" {
		t.Fatal("route addition mutated original snapshot")
	}
	for _, want := range []string{"1", "2"} {
		if got := request(original, "GET", "/").Body.String(); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	app := nancy.New("/").Include(original)
	_ = original.Get("/later", func() string { return "Later" })
	if request(app, "GET", "/later").Code != 404 {
		t.Fatal("included snapshot changed")
	}
}

func TestRejectedRequestsDoNotInvokeHandlers(t *testing.T) {
	app := nancy.New("/").Get("/", func() string { t.Fatal("rejected request invoked handler"); return "" })
	if request(app, "POST", "/").Code != 405 || request(app, "GET", "/missing").Code != 404 {
		t.Fatal("unexpected rejection status")
	}
	if request(nancy.New("/"), "GET", "/").Code != 404 {
		t.Fatal("empty module must return 404")
	}
}

func TestStandardMiddlewareComposesWithModules(t *testing.T) {
	app := nancy.New("/").Get("/", func() string { return "Hello" })
	middleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Middleware", "net/http")
			next.ServeHTTP(w, r)
		})
	}
	response := request(middleware(app), "GET", "/")
	if response.Header().Get("X-Middleware") != "net/http" || response.Header().Get("Content-Type") != "text/plain; charset=utf-8" || response.Body.String() != "Hello" {
		t.Fatalf("middleware response = %v %q", response.Header(), response.Body.String())
	}
}

func TestContextAndConcurrentApplicationReuse(t *testing.T) {
	var visits atomic.Uint64
	app := nancy.New("/hello").Get("/", func(c *nancy.Context) string {
		if c.Route.Path != "/hello/" || c.Route.Module != "/hello" || c.Route.Method != "GET" || c.Request.URL.Query().Get("name") != "Nancy" {
			t.Errorf("unexpected context: %+v", c)
		}
		return fmt.Sprintf("Visit %d", visits.Add(1))
	})
	var group sync.WaitGroup
	for range 32 {
		group.Add(1)
		go func() {
			defer group.Done()
			if response := request(app, "GET", "/hello/?name=Nancy"); response.Code != 200 {
				t.Errorf("got status %d", response.Code)
			}
		}()
	}
	group.Wait()
	if visits.Load() != 32 {
		t.Fatalf("visits = %d", visits.Load())
	}
}

func TestInvalidDeclarationsFailBeforeServing(t *testing.T) {
	cases := map[string]func(){
		"duplicate": func() { nancy.New("/").Get("/", func() string { return "a" }).Get("/", func() string { return "b" }) },
		"include conflict": func() {
			nancy.New("/").Get("/", func() string { return "a" }).Include(nancy.New("/").Get("/", func() string { return "b" }))
		},
		"nil module":          func() { nancy.New("/").Include(nil) },
		"nil handler":         func() { nancy.New("/").Get("/", nil) },
		"typed nil handler":   func() { var f func() string; nancy.New("/").Get("/", f) },
		"unsupported handler": func() { nancy.New("/").Get("/", func() int { return 42 }) },
		"invalid method":      func() { nancy.New("/").Handle("BAD METHOD", "/", func() string { return "" }) },
	}
	for _, path := range []string{"", "relative", "/hello?query=1", "/hello#fragment", "/{name", "/a//b", "/a\nb", "/a\vb", "/\xff"} {
		cases["prefix "+path] = func() { nancy.New(path) }
		cases["path "+path] = func() { nancy.New("/").Get(path, func() string { return "" }) }
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected registration panic")
				}
			}()
			call()
		})
	}
}
