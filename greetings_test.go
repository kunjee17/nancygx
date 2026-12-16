package nancygx_test

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	nancy "github.com/kunjee17/nancygx"
)

func TestParametersAreDecodedOnceAfterRouteMatching(t *testing.T) {
	app := nancy.New("/hello").Get("/{name}", func(c *nancy.Context) string { return c.Params["name"] })
	for path, want := range map[string]string{
		"/hello/Nancy%20Rust":    "Nancy Rust",
		"/hello/%E2%9C%93":       "✓",
		"/hello/a%2Fb":           "a/b",
		"/hello/a%252Fb":         "a%2Fb",
		"/hello/a+b":             "a+b",
		"/hello/Rust?name=Other": "Rust",
	} {
		got := request(app, "GET", path)
		if got.Code != 200 || got.Body.String() != want {
			t.Fatalf("%s = %d %q, want %q", path, got.Code, got.Body.String(), want)
		}
	}
}

func TestInvalidEncodingIsRejectedBeforeHooksAndHandlers(t *testing.T) {
	app := nancy.New("/hello").
		Before(func(*nancy.Context) *nancy.Response { t.Fatal("invalid path invoked hook"); return nil }).
		Get("/{name}", func() string { t.Fatal("invalid path invoked handler"); return "" })
	for _, path := range []string{"/hello/%", "/hello/%2", "/hello/%GG", "/hello/%FF"} {
		// net/http's URL parser rejects malformed escapes before ServeHTTP. Build
		// a synthetic origin-form target to test direct in-memory dispatch too.
		r := httptest.NewRequest("GET", "/hello/placeholder", nil)
		r.RequestURI = path
		if strings.HasSuffix(path, "%FF") {
			r = httptest.NewRequest("GET", path, nil)
		}
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		if w.Code != 400 {
			t.Fatalf("%s = %d", path, w.Code)
		}
	}
}

func TestLiteralRoutesWinAndParametersNeverLeak(t *testing.T) {
	app := nancy.New("/").
		Get("/users/{id}/posts/{post}", func(c *nancy.Context) string { return c.Params["id"] + ":" + c.Params["post"] }).
		Get("/users/new/posts/latest", func(c *nancy.Context) string {
			if len(c.Params) != 0 {
				t.Error("literal route received captures")
			}
			return "Literal"
		})
	for _, tc := range []struct{ path, body string }{
		{"/users/42/posts/7", "42:7"}, {"/users/new/posts/latest", "Literal"}, {"/users/99/posts/1", "99:1"},
	} {
		if got := request(app, "GET", tc.path); got.Code != 200 || got.Body.String() != tc.body {
			t.Fatalf("%s = %d %q", tc.path, got.Code, got.Body.String())
		}
	}
	for _, path := range []string{"/users//posts/7", "/users/42/posts/", "/users/42/posts/7/extra"} {
		if got := request(app, "GET", path); got.Code != 404 {
			t.Fatalf("%s = %d", path, got.Code)
		}
	}
	// Registration order does not override literal specificity.
	reversed := nancy.New("/").Get("/users/new", func() string { return "Literal" }).Get("/users/{id}", func() string { return "Capture" })
	if got := request(reversed, "GET", "/users/new").Body.String(); got != "Literal" {
		t.Fatalf("reversed order = %q", got)
	}
}

func TestBeforeHooksAreOrderedAndApplyToEarlierAndLaterRoutes(t *testing.T) {
	var calls []string
	base := nancy.New("/").Get("/earlier", func() string { t.Fatal("short-circuited handler ran"); return "" })
	guarded := base.Before(func(*nancy.Context) *nancy.Response { calls = append(calls, "first"); return nil }).
		Before(func(*nancy.Context) *nancy.Response {
			calls = append(calls, "second")
			return &nancy.Response{StatusCode: 403}
		}).
		Before(func(*nancy.Context) *nancy.Response { t.Fatal("later hook ran"); return nil }).
		Get("/later", func() string { t.Fatal("short-circuited handler ran"); return "" })
	for _, path := range []string{"/earlier", "/later"} {
		calls = nil
		got := request(guarded, "GET", path)
		if got.Code != 403 || got.Body.Len() != 0 || !reflect.DeepEqual(calls, []string{"first", "second"}) {
			t.Fatalf("%s = %d %q calls=%v", path, got.Code, got.Body.String(), calls)
		}
	}
}

func TestRootHooksDoNotLeakIntoIncludedOrNestedModules(t *testing.T) {
	public := nancy.New("/public").Get("/", func() string { return "Public" })
	child := nancy.New("/child").Get("/", func() string { return "Child" })
	app := nancy.New("/").Get("/private", func() string { return "Private" }).
		Include(public.Include(child)).Before(func(*nancy.Context) *nancy.Response { return &nancy.Response{StatusCode: 403} })
	if request(app, "GET", "/private").Code != 403 {
		t.Fatal("root route was not guarded")
	}
	for path, want := range map[string]string{"/public/": "Public", "/child/": "Child"} {
		if got := request(app, "GET", path); got.Code != 200 || got.Body.String() != want {
			t.Fatalf("%s = %d %q", path, got.Code, got.Body.String())
		}
	}
	// Hooks declared before inclusion also remain local.
	app = nancy.New("/").Before(func(*nancy.Context) *nancy.Response { return &nancy.Response{StatusCode: 403} }).Include(public)
	if request(app, "GET", "/public/").Code != 200 {
		t.Fatal("earlier root hook leaked")
	}
}

func TestBeforeHooksPreserveModuleSnapshots(t *testing.T) {
	original := nancy.New("/").Get("/", func() string { return "Open" })
	guarded := original.Before(func(*nancy.Context) *nancy.Response { return &nancy.Response{StatusCode: 403} })
	if request(original, "GET", "/").Code != 200 || request(guarded, "GET", "/").Code != 403 {
		t.Fatal("Before changed original snapshot")
	}
	// Extending a hook list must not overwrite a sibling's shared backing array.
	pass := original.Before(func(*nancy.Context) *nancy.Response { return nil })
	first := pass.Before(func(*nancy.Context) *nancy.Response { return &nancy.Response{StatusCode: 401} })
	second := pass.Before(func(*nancy.Context) *nancy.Response { return &nancy.Response{StatusCode: 429} })
	if request(pass, "GET", "/").Code != 200 || request(first, "GET", "/").Code != 401 || request(second, "GET", "/").Code != 429 {
		t.Fatal("sibling hooks leaked")
	}
}

func TestRoutingErrorsDoNotExecuteBeforeHooks(t *testing.T) {
	app := nancy.New("/").Before(func(*nancy.Context) *nancy.Response { t.Fatal("routing error invoked hook"); return nil }).Get("/hello/{name}", func() string { return "Hello" })
	for _, tc := range []struct {
		method, path string
		code         int
	}{
		{"GET", "/missing", 404}, {"POST", "/hello/Nancy", 405}, {"OPTIONS", "/hello/Nancy", 200},
	} {
		if got := request(app, tc.method, tc.path); got.Code != tc.code {
			t.Fatalf("%s %s = %d", tc.method, tc.path, got.Code)
		}
	}
}

func TestBeforeContextAndCustomResponse(t *testing.T) {
	app := nancy.New("/hello").Before(func(c *nancy.Context) *nancy.Response {
		if c.Request.Method != "GET" || c.Request.URL.Path != "/hello/Nancy" || c.Route.Path != "/hello/{name}" {
			t.Errorf("unexpected context: %+v", c)
		}
		if value, ok := c.Param("name"); !ok || value != "Nancy" {
			t.Errorf("name = %q %v", value, ok)
		}
		if _, ok := c.Param("missing"); ok {
			t.Error("missing capture exists")
		}
		response := nancy.Status(429).WithHeader("Retry-After", "1")
		return &response
	}).Get("/{name}", func() string { t.Fatal("guarded handler ran"); return "" })
	if got := request(app, "GET", "/hello/Nancy"); got.Code != 429 || got.Header().Get("Retry-After") != "1" || got.Body.Len() != 0 {
		t.Fatalf("got %d %v %q", got.Code, got.Header(), got.Body.String())
	}
}

func TestBeforeMayEnrichRequestContext(t *testing.T) {
	app := nancy.New("/").Before(func(c *nancy.Context) *nancy.Response {
		c.Request.Header.Set("X-Enriched", c.Params["name"])
		return nil
	}).
		Get("/hello/{name}", func(c *nancy.Context) string { return c.Request.Header.Get("X-Enriched") })
	if got := request(app, "GET", "/hello/Nancy"); got.Body.String() != "Nancy" {
		t.Fatalf("got %q", got.Body.String())
	}
}

func TestBeforePanicsBecomeSafe500AndAbortSentinelPropagates(t *testing.T) {
	app := nancy.New("/").Before(func(*nancy.Context) *nancy.Response { panic("secret") }).Get("/", func() string { t.Fatal("handler after failed hook"); return "" })
	for _, method := range []string{"GET", "HEAD"} {
		if got := request(app, method, "/"); got.Code != 500 || got.Body.Len() != 0 {
			t.Fatalf("%s = %d %q", method, got.Code, got.Body.String())
		}
	}
	abort := nancy.New("/").Before(func(*nancy.Context) *nancy.Response { panic(http.ErrAbortHandler) }).Get("/", func() string { return "" })
	defer func() {
		if recover() != http.ErrAbortHandler {
			t.Fatal("abort sentinel was swallowed")
		}
	}()
	request(abort, "GET", "/")
}

func TestCaptureAndHookDeclarationsFailAtRegistration(t *testing.T) {
	cases := map[string]func(){
		"same shape": func() {
			nancy.New("/").Get("/{name}", func() string { return "" }).Get("/{other}", func() string { return "" })
		},
		"crossing equal specificity": func() {
			nancy.New("/").Get("/users/new/{post}", func() string { return "" }).Get("/users/{id}/latest", func() string { return "" })
		},
		"included conflict": func() {
			nancy.New("/").Get("/{name}", func() string { return "" }).Include(nancy.New("/").Get("/{other}", func() string { return "" }))
		},
		"nil hook": func() { nancy.New("/").Before(nil) },
	}
	for _, path := range []string{"/{name", "/name}", "/{}", "/{1name}", "/{name}/{name}", "/{name:unknown}", "/{name??}", "/{name**}", "/{file}.{file}", "/prefix{name"} {
		cases[path] = func() { nancy.New("/").Get(path, func() string { return "" }) }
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
	// Differing lengths, literal segments and methods are not ambiguous.
	_ = nancy.New("/").Get("/users/{id}", func() string { return "" }).Get("/posts/{id}", func() string { return "" }).
		Get("/users/{id}/posts", func() string { return "" }).Post("/users/{name}", func() string { return "" })
}

func TestCaptureMethodsDeduplicateAllowAndHonorHeadSelection(t *testing.T) {
	app := nancy.New("/").Get("/items/{id}", func(c *nancy.Context) string { return c.Params["id"] }).
		Get("/items/new", func() string { return "New" }).Post("/items/{id}", func() string { return "post" })
	for method, want := range map[string]int{"OPTIONS": 200, "PATCH": 405} {
		if got := request(app, method, "/items/new"); got.Code != want || got.Header().Get("Allow") != "GET, POST" {
			t.Fatalf("%s = %d %v", method, got.Code, got.Header())
		}
	}
	if got := request(app, "HEAD", "/items/Nancy"); got.Code != 200 || got.Body.Len() != 0 || got.Header().Get("Content-Length") != "5" {
		t.Fatalf("HEAD = %d %v %q", got.Code, got.Header(), got.Body.String())
	}
}

func TestCapturedParametersAreIsolatedAcrossConcurrentRequests(t *testing.T) {
	var visits atomic.Uint64
	app := nancy.New("/").Before(func(c *nancy.Context) *nancy.Response {
		if c.Params["name"] == "" {
			t.Error("missing capture in hook")
		}
		return nil
	}).Get("/hello/{name}", func(c *nancy.Context) string { visits.Add(1); return c.Params["name"] })
	var group sync.WaitGroup
	for i := range 32 {
		group.Add(1)
		go func() {
			defer group.Done()
			name := fmt.Sprint(i)
			got := request(app, "GET", "/hello/"+name)
			if got.Code != 200 || got.Body.String() != name {
				t.Errorf("%s = %d %q", name, got.Code, got.Body.String())
			}
		}()
	}
	group.Wait()
	if visits.Load() != 32 {
		t.Fatalf("visits = %d", visits.Load())
	}
}

func TestMalformedEscapesAreRejectedOnNativeHTTPBoundary(t *testing.T) {
	var calls atomic.Uint64
	app := nancy.New("/hello").Before(func(*nancy.Context) *nancy.Response { calls.Add(1); return nil }).Get("/{name}", func() string { calls.Add(1); return "unexpected" })
	server := httptest.NewServer(app)
	defer server.Close()
	for _, path := range []string{"/hello/%", "/hello/%2", "/hello/%GG", "/hello/%FF"} {
		conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
			conn.Close()
			t.Fatal(err)
		}
		_, err = fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n", path)
		if err != nil {
			conn.Close()
			t.Fatal(err)
		}
		response, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			conn.Close()
			t.Fatal(err)
		}
		response.Body.Close()
		conn.Close()
		if response.StatusCode != 400 {
			t.Fatalf("%s = %d", path, response.StatusCode)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("invalid requests invoked hooks/handlers %d times", calls.Load())
	}
}

func TestLiteralPunctuationRemainsCompatibleWithURLPathEncoding(t *testing.T) {
	for _, path := range []string{"/a;b", "/a,b", "/a+b", "/a:b", "/a@b", "/雪"} {
		app := nancy.New("/").Get(path, func() string { return "literal" })
		if got := request(app, "GET", path); got.Code != 200 || got.Body.String() != "literal" {
			t.Fatalf("%s = %d %q", path, got.Code, got.Body.String())
		}
	}
}
