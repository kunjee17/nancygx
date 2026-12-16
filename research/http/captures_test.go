package researchhttp_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/chi/v5"
)

func TestNativeCaptures(t *testing.T) {
	for _, tc := range []struct {
		name              string
		build             func() (http.Handler, func(string, http.HandlerFunc), func(*http.Request, string) string)
		parameter         string
		tail, tailPattern string
		middlePattern     string
		constrained       string
		numericResult     string
	}{
		{"net-http", serveMuxPatterns, "{value}", "value", "{value...}", "{value...}/end", "{value:[0-9]+}", "any:42"},
		{"chi", chiPatterns, "{value}", "*", "*", "*/end", "{value:[0-9]+}", "digits:42"},
		{"gin", ginPatterns, ":value", "value", "*value", "*value/end", ":digits", "any:42"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, get, parameter := tc.build()
			capture := func(label, key string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					_, _ = io.WriteString(w, label+":"+parameter(r, key))
				}
			}
			get("/items/"+tc.parameter, capture("any", "value"))
			if tc.name == "chi" {
				get("/items/"+tc.constrained, capture("digits", "value"))
			} else {
				assertRegistrationPanic(t, func() {
					get("/items/"+tc.constrained, capture("digits", "value"))
				})
				// Some routers mutate their tree before reporting a panic.
				handler, get, parameter = tc.build()
				get("/items/"+tc.parameter, capture("any", "value"))
			}
			assertRoute(t, handler, "/items/42", 200, tc.numericResult)
			assertRoute(t, handler, "/items/ada", 200, "any:ada")

			get("/notes/"+tc.parameter, capture("present", "value"))
			assertRoute(t, handler, "/notes", 404, "")
			assertRoute(t, handler, "/notes/ada", 200, "present:ada")
			get("/notes", marker("omitted:default"))
			assertRoute(t, handler, "/notes", 200, "omitted:default")

			get("/assets/"+tc.tailPattern, capture("tail", tc.tail))
			wantTail := "tail:one/two/three"
			if tc.name == "gin" {
				wantTail = "tail:/one/two/three"
			}
			assertRoute(t, handler, "/assets/one/two/three", 200, wantTail)
			assertRegistrationPanic(t, func() {
				get("/other/"+tc.middlePattern, capture("middle", tc.tail))
			})
		})
	}
}

func serveMuxPatterns() (http.Handler, func(string, http.HandlerFunc), func(*http.Request, string) string) {
	mux := http.NewServeMux()
	return mux, func(pattern string, h http.HandlerFunc) { mux.HandleFunc("GET "+pattern, h) }, (*http.Request).PathValue
}

func chiPatterns() (http.Handler, func(string, http.HandlerFunc), func(*http.Request, string) string) {
	mux := chi.NewRouter()
	return mux, mux.Get, chi.URLParam
}

func ginPatterns() (http.Handler, func(string, http.HandlerFunc), func(*http.Request, string) string) {
	engine := gin.New()
	get := func(pattern string, handler http.HandlerFunc) {
		engine.GET(pattern, func(c *gin.Context) {
			for _, p := range c.Params {
				c.Request.SetPathValue(p.Key, p.Value)
			}
			handler(c.Writer, c.Request)
		})
	}
	return engine, get, (*http.Request).PathValue
}

func assertRegistrationPanic(t *testing.T, register func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("registration did not panic")
		}
	}()
	register()
}

func assertRoute(t *testing.T, handler http.Handler, path string, status int, body string) {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	if recorder.Code != status {
		t.Errorf("GET %s status = %d, want %d", path, recorder.Code, status)
		return
	}
	if body != "" {
		assertBody(t, recorder, body)
	}
}
