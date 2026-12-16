package nancygx_test

import (
	"errors"
	"fmt"
	n "github.com/kunjee17/nancygx"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestQueryErrorsAndRawURLPreservation(t *testing.T) {
	for _, q := range []string{"x=1&x=2&empty=&u=%E2%98%83&s=a+b&p=%252F", "ok=1&bad=%GG", "x=%FF", "%FF=x", "x=a;b"} {
		t.Run(q, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/", nil)
			req.URL.RawQuery = q
			req.RequestURI = "/?" + q
			app := n.New("/").Get("/", func(c *n.Context) string {
				c.Request.URL.RawQuery = "changed"
				if c.RawURI() != "/?"+q || c.RawQuery() != q {
					t.Fatal("raw changed")
				}
				d, e := c.Query()
				if q != "x=1&x=2&empty=&u=%E2%98%83&s=a+b&p=%252F" {
					if e == nil || d != nil {
						t.Fatal(d, e)
					}
					return ""
				}
				for k, w := range map[string]string{"empty": "", "u": "☃", "s": "a b", "p": "%2F"} {
					v, e := n.Convert[string](d.Lookup(k))
					if e != nil || v != w {
						t.Fatal(k, v, e)
					}
				}
				return ""
			})
			app.ServeHTTP(httptest.NewRecorder(), req)
		})
	}
}
func TestRequestContextConcurrentIsolation(t *testing.T) {
	shared := n.Text("safe").WithHeader("X-Test", "safe")
	var retained sync.Map
	app := n.New("/").Get("/{id}", func(c *n.Context) (n.Response, error) {
		if c.Response != nil || len(c.Items) != 0 {
			t.Error("initial state")
		}
		id, _ := n.Param[string](c, "id")
		c.Items["id"] = id
		retained.Store(id, c)
		switch id {
		case "panic":
			panic("oops")
		case "error":
			return shared, errors.New("oops")
		case "invalid":
			return shared.WithStatus(1), nil
		}
		return shared, nil
	})
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id := fmt.Sprint(i)
			app.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/"+id, nil))
		}()
	}
	wg.Wait()
	retained.Range(func(k, v any) bool {
		c := v.(*n.Context)
		if c.Items["id"] != k || c.Response == nil || string(c.Response.Body) != "safe" {
			t.Error("leak")
		}
		c.Response.Body[0] = 'X'
		c.Response.Header.Set("X-Test", "changed")
		return true
	})
	for _, id := range []string{"again", "panic", "error", "invalid"} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", "/"+id, nil))
		v, _ := retained.Load(id)
		c := v.(*n.Context)
		want := http.StatusInternalServerError
		if id == "again" {
			want = 200
			if w.Body.String() != "safe" || w.Header().Get("X-Test") != "safe" {
				t.Fatal("reused response mutated")
			}
		}
		if c.Response.StatusCode != want || w.Code != want {
			t.Fatal(c.Response, w.Code)
		}
	}
}

type unreadBody struct{ reads int }

func (b *unreadBody) Read([]byte) (int, error) { b.reads++; panic("query read body") }
func (*unreadBody) Close() error               { return nil }
func TestQueryFallbackAndOwnership(t *testing.T) {
	req := httptest.NewRequest("GET", "/x?value=7", nil)
	req.RequestURI = ""
	body := &unreadBody{}
	req.Body = body
	completed := false
	app := n.New("/").Get("/x", func(c *n.Context) string {
		if c.Request != req || c.RawURI() != "/x?value=7" {
			t.Fatal("fallback")
		}
		v, e := n.Query[int](c, "value")
		if e != nil || v != 7 {
			t.Fatal(v, e)
		}
		d, _ := c.Query()
		d["value"].([]string)[0] = "changed"
		v, e = n.Query[int](c, "value")
		if e != nil || v != 7 {
			t.Fatal("query leaked")
		}
		if _, e = n.Query[int](c, "missing"); !errors.Is(e, n.ErrMissingValue) {
			t.Fatal(e)
		}
		if _, e = n.Param[int](c, "missing"); !errors.Is(e, n.ErrMissingValue) {
			t.Fatal(e)
		}
		completed = true
		return ""
	})
	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, req)
	if body.reads != 0 || !completed || recorder.Code != http.StatusOK {
		t.Fatalf("reads=%d completed=%v status=%d", body.reads, completed, recorder.Code)
	}
}

func TestMalformedQueryDoesNotReadBody(t *testing.T) {
	req := httptest.NewRequest("GET", "/x?bad=%GG", nil)
	body := &unreadBody{}
	req.Body = body
	completed := false
	app := n.New("/").Get("/x", func(c *n.Context) string {
		d, err := c.Query()
		if err == nil || d != nil {
			t.Error("expected nil map and query error")
		}
		completed = true
		return ""
	})
	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, req)
	if body.reads != 0 || !completed || recorder.Code != http.StatusOK {
		t.Fatalf("reads=%d completed=%v status=%d", body.reads, completed, recorder.Code)
	}
}
