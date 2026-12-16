package nancygx

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

func TestNancyRouteSyntaxFromTaggedFixtures(t *testing.T) {
	cases := []struct {
		pattern, path string
		params        map[string]string
	}{
		{"/{test?}", "/", map[string]string{}},
		{"/moo/{test?}/moo", "/moo/moo", map[string]string{}},
		{"/moo/{test?}/moo", "/moo/hello/moo", map[string]string{"test": "hello"}},
		{"/boo/{woo?test}/laa", "/boo/laa", map[string]string{"woo": "test"}},
		{"/{file}.{extension}", "/hello.txt", map[string]string{"file": "hello", "extension": "txt"}},
		{"/{file}.html", "/.html", map[string]string{"file": ""}},
		{`/regex/(?<foo>\d{2,4})/{bar}`, "/regex/x123y/end", map[string]string{"0": "123", "1": "123", "foo": "123", "bar": "end"}},
		{`/^(?:(?<id>videos/\d{1,10})(?:/{0,1}(?<slug>.*)))$`, "/videos/123/slug", map[string]string{"0": "videos/123/slug", "1": "videos/123", "2": "slug", "id": "videos/123", "slug": "slug"}},
	}
	for _, tt := range cases {
		t.Run(tt.pattern+tt.path, func(t *testing.T) {
			app := New("/").Get(tt.pattern, func(c *Context) string {
				if !reflect.DeepEqual(map[string]string(c.Params), tt.params) {
					t.Errorf("params %v want %v", c.Params, tt.params)
				}
				return "ok"
			})
			w := httptest.NewRecorder()
			app.ServeHTTP(w, httptest.NewRequest("GET", tt.path, nil))
			if w.Code != 200 {
				t.Fatalf("status %d", w.Code)
			}
		})
	}
}

func TestGreedyCapturesRequireContentAndPreserveSuffix(t *testing.T) {
	for _, tt := range []struct {
		pattern, path, want string
		status              int
	}{
		{"/g/{x*}", "/g", "", 404}, {"/g/{x*}", "/g/", "", 404},
		{"/g/{x*}", "/g/one", "one", 200}, {"/g/{x*}", "/g/one/two", "one/two", 200},
		{"/g/{x*}/end", "/g/end", "", 404}, {"/g/{x*}/end", "/g/a/end/end", "a/end", 200},
		{"/g/{x*}/end/{y}", "/g/a/b/end/z", "a/b", 200},
		{"/g/{x*}/end", "/g/caf%C3%A9/a%2Fb/%252F/end", "café/a/b/%2F", 200},
		{"/g/{x*}/end", "/g/a//end", "", 404},
	} {
		t.Run(tt.path+tt.pattern, func(t *testing.T) {
			app := New("/").Get(tt.pattern, func(c *Context) string { return c.Params["x"] })
			w := httptest.NewRecorder()
			app.ServeHTTP(w, httptest.NewRequest("GET", tt.path, nil))
			if w.Code != tt.status || (w.Code == 200 && w.Body.String() != tt.want) {
				t.Fatalf("%d %q", w.Code, w.Body.String())
			}
		})
	}
}
func TestRegexAndPatternValidation(t *testing.T) {
	for _, pattern := range []string{"/{x??}", "/{x?d?e}", "/{x:unknown}", "/{x=default}", "/{x}/{x}", "/{x}.{x}", "/(?<x>a)(?<x>b)", "/(?=a)", `/(a)\1`, `/(a)\123`, "/(a", "/a?query", "/a#fragment", "/a//b", "/^(a)/tail", "/" + strings.Repeat("a", 8192)} {
		t.Run(pattern, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("accepted invalid pattern")
				}
			}()
			New("/").Get(pattern, func() string { return "" })
		})
	}
	for _, tt := range []struct {
		pattern, path string
		status        int
	}{
		{"/{x}.html", "/file%2Ehtml", 404}, {"/{x}.html", "/a%2Fb.html", 200},
		{`/(?<x>a.b)`, "/a%2Fb", 200}, {"/{x?}", "//", 404},
		{"/{x?d}/end", "//end", 404}, {`/(?:foo)`, "/xfooy", 200},
		{`/([()])`, "/%28", 200}, {`/(a\/b)`, "/a%2Fb", 200},
	} {
		app := New("/").Get(tt.pattern, func() string { return "ok" })
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", tt.path, nil))
		if w.Code != tt.status {
			t.Errorf("%s %s status %d", tt.pattern, tt.path, w.Code)
		}
	}
	p := compilePattern("/" + strings.Repeat("a/", 250) + "end")
	_, ok, err := p.match(make([]pathSegment, 2049))
	if ok || err == nil {
		t.Fatal("missing work limit")
	}
	var b strings.Builder
	b.WriteString("/")
	for i := 0; i < 120; i++ {
		fmt.Fprintf(&b, "{x%d?}/", i)
	}
	b.WriteString("end")
	p = compilePattern(b.String())
	req := httptest.NewRequest("GET", "/"+strings.Repeat("a/", 120)+"miss", nil)
	path, _ := requestPath(req)
	_, ok, _ = p.match(path)
	if ok {
		t.Fatal("adversarial mismatch accepted")
	}
}
func TestRoutingConcurrentCaptures(t *testing.T) {
	app := New("/{owner}").Get("/{file}.{ext}", func(c *Context) string { return c.Params["owner"] + ":" + c.Params["file"] })
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			app.ServeHTTP(w, httptest.NewRequest("GET", "/alice/file.txt", nil))
			if w.Body.String() != "alice:file" {
				t.Errorf("capture leak: %s", w.Body.String())
			}
		}()
	}
	wg.Wait()
}
func FuzzCompositeCaptureRoundTrip(f *testing.F) {
	for _, s := range []string{"café", "a/b", "%2F", "a.b", ""} {
		f.Add(s)
	}
	p := compilePattern("/{x}.html")
	f.Fuzz(func(t *testing.T, s string) {
		if !utf8.ValidString(s) || strings.ContainsAny(s, "\r\n") || len(s) > 2000 {
			return
		}
		req := httptest.NewRequest("GET", "/"+url.PathEscape(s)+".html", nil)
		path, valid := requestPath(req)
		if !valid {
			t.Fatal("invalid roundtrip")
		}
		result, ok, err := p.match(path)
		if err != nil || !ok || result.params["x"] != s {
			t.Fatalf("roundtrip %q: %v %v %v", s, result, ok, err)
		}
	})
}
func TestRoutingSyntaxGolden(t *testing.T) {
	data, err := os.ReadFile("testdata/routing-syntax.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Pattern, Path string
		Params        map[string]string
		Match         bool
	}
	if err = json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tt := range cases {
		p := compilePattern(tt.Pattern)
		path, valid := requestPath(httptest.NewRequest("GET", tt.Path, nil))
		got, ok, err := p.match(path)
		if !valid || err != nil || ok != tt.Match || (ok && !reflect.DeepEqual(got.params, tt.Params)) {
			t.Errorf("%+v: %+v %v %v", tt, got, ok, err)
		}
	}
}

func TestRouteWorkBoundsBeforeHooks(t *testing.T) {
	calls := 0
	app := New("/").WithState(func(*Context) (any, error) { calls++; return nil, nil }).Before(func(*Context) *Response { calls++; return nil }).Get("/{x*}/end", func() string { calls++; return "ok" })
	for _, target := range []string{"/" + strings.Repeat("x", 65537), "/" + strings.Repeat("a/", 2048)} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", target, nil))
		if w.Code != 500 || calls != 0 {
			t.Fatalf("unbounded path: %d calls=%d", w.Code, calls)
		}
	}
	p := compilePattern("/{x*}/end")
	path, valid := requestPath(httptest.NewRequest("GET", "/"+strings.Repeat("abcdefghij/", 1000)+"miss", nil))
	_, ok, err := p.match(path)
	if !valid || ok || err == nil {
		t.Fatal("candidate input budget not enforced")
	}
}

func TestLiteralParenthesesKeepStructuralSegments(t *testing.T) {
	for _, path := range []string{"/a(b/c)", "/a(b", "/a)b", "/a(b/c", "/file({name})/a("} {
		t.Run(path, func(t *testing.T) {
			defer func() {
				if err := recover(); err != nil {
					t.Errorf("literal parentheses rejected: %v", err)
				}
			}()
			parts := splitPattern(path)
			if !reflect.DeepEqual(parts, strings.Split(path, "/")) {
				t.Errorf("segments %q want %q", parts, strings.Split(path, "/"))
			}
			compilePattern(path)
		})
	}
}
