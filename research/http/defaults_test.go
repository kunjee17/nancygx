package researchhttp_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/chi/v5"
)

func TestNativeRouting(t *testing.T) {
	for _, tc := range []struct {
		name    string
		build   func() (http.Handler, func(string, http.HandlerFunc))
		head    int
		options int
		allow   string
		overlap string
	}{
		{"net-http", func() (http.Handler, func(string, http.HandlerFunc)) {
			mux := http.NewServeMux()
			return mux, func(pattern string, h http.HandlerFunc) { mux.HandleFunc("GET "+pattern, h) }
		}, 200, 405, "GET, HEAD", ""},
		{"chi", func() (http.Handler, func(string, http.HandlerFunc)) {
			mux := chi.NewRouter()
			return mux, mux.Get
		}, 405, 405, "GET", "literal-first"},
		{"gin", func() (http.Handler, func(string, http.HandlerFunc)) {
			engine := gin.New()
			return engine, func(pattern string, h http.HandlerFunc) { engine.GET(pattern, gin.WrapF(h)) }
		}, 404, 404, "", "literal-first"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, get := tc.build()
			wildcard := "/hello/{name}"
			if tc.name == "gin" {
				wildcard = "/hello/:name"
			}
			get(wildcard, marker("wildcard"))
			get("/hello/world", marker("literal"))
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/hello/world", nil))
			assertBody(t, recorder, "literal")
			for _, probe := range []struct {
				method string
				status int
			}{{http.MethodHead, tc.head}, {http.MethodOptions, tc.options}} {
				recorder = httptest.NewRecorder()
				handler.ServeHTTP(recorder, httptest.NewRequest(probe.method, "/hello/world", nil))
				if recorder.Code != probe.status {
					t.Fatalf("%s status = %d, want %d", probe.method, recorder.Code, probe.status)
				}
				if probe.status != http.StatusOK {
					assertHeader(t, recorder, "Allow", tc.allow)
				}
			}

			handler, get = tc.build()
			first, second := "/{name}/end", "/fixed/{name}"
			if tc.name == "gin" {
				first, second = "/:name/end", "/fixed/:name"
			}
			get(first, marker("wildcard-first"))
			if tc.overlap == "" {
				defer func() {
					if recover() == nil {
						t.Error("overlapping patterns registered without a panic")
					}
				}()
				get(second, marker("literal-first"))
				return
			}
			get(second, marker("literal-first"))
			recorder = httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/fixed/end", nil))
			assertBody(t, recorder, tc.overlap)
		})
	}
}

func marker(value string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, value)
	}
}
