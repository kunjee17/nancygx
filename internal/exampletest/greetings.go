// Package exampletest holds the behavior contract shared by both example APIs.
package exampletest

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	nancy "github.com/kunjee17/nancygx"
)

// Greetings runs the same module/guard/state contract for either factory style.
func Greetings(t *testing.T, factory func(*atomic.Uint64) *nancy.Nancy) {
	t.Helper()
	t.Run("guard and independent modules", func(t *testing.T) {
		visits := new(atomic.Uint64)
		app := factory(visits)
		check := func(path, key string, status int, body string) {
			t.Helper()
			r := httptest.NewRequest("GET", path, nil)
			if key != "" {
				r.Header.Set("X-Demo-Key", key)
			}
			w := httptest.NewRecorder()
			app.ServeHTTP(w, r)
			if w.Code != status || w.Body.String() != body {
				t.Fatalf("%s (key %q) = %d %q", path, key, w.Code, w.Body.String())
			}
		}
		for _, key := range []string{"", "wrong"} {
			check("/greetings/hello/Nancy", key, 403, "")
		}
		if visits.Load() != 0 {
			t.Fatal("rejected requests incremented counter")
		}
		check("/stats/", "", 200, "Visits: 0\n")
		for i, tc := range []struct{ path, name string }{
			{"Nancy", "Nancy"}, {"Go", "Go"}, {"a%2Fb", "a/b"}, {"a%252Fb", "a%2Fb"}, {"%E9%9B%AA", "雪"}, {"a+b", "a+b"},
		} {
			check("/greetings/hello/"+tc.path, "nancy", 200, fmt.Sprintf("Hello, %s! Visit %d.\n", tc.name, i+1))
		}
		check("/stats/", "", 200, "Visits: 6\n")
		check("/", "", 200, "Hello, world!\n")
	})
	t.Run("routing errors bypass guard", func(t *testing.T) {
		visits := new(atomic.Uint64)
		app := factory(visits)
		for _, tc := range []struct {
			method, path string
			status       int
		}{
			{"GET", "/greetings/missing", 404}, {"POST", "/greetings/hello/Nancy", 405}, {"OPTIONS", "/greetings/hello/Nancy", 200},
		} {
			w := httptest.NewRecorder()
			app.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status {
				t.Fatalf("%s %s = %d", tc.method, tc.path, w.Code)
			}
		}
		if visits.Load() != 0 {
			t.Fatal("routing failures incremented counter")
		}
	})
	t.Run("concurrent state", func(t *testing.T) {
		visits := new(atomic.Uint64)
		app := factory(visits)
		var group sync.WaitGroup
		for i := range 32 {
			group.Add(1)
			go func() {
				defer group.Done()
				r := httptest.NewRequest("GET", fmt.Sprintf("/greetings/hello/%d", i), nil)
				r.Header.Set("X-Demo-Key", "nancy")
				w := httptest.NewRecorder()
				app.ServeHTTP(w, r)
				if w.Code != 200 || !strings.HasPrefix(w.Body.String(), fmt.Sprintf("Hello, %d! Visit ", i)) {
					t.Errorf("%d = %d %q", i, w.Code, w.Body.String())
				}
			}()
		}
		group.Wait()
		if visits.Load() != 32 {
			t.Fatalf("visits = %d", visits.Load())
		}
	})
	t.Run("native HTTP", func(t *testing.T) {
		server := httptest.NewServer(factory(new(atomic.Uint64)))
		defer server.Close()
		r, err := http.NewRequest("GET", server.URL+"/greetings/hello/Nancy", nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("X-Demo-Key", "nancy")
		response, err := server.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
			t.Fatalf("native response = %d %v", response.StatusCode, response.Header)
		}
	})
}
