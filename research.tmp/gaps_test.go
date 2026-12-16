package gaps

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServeMuxMethodDefaults(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-ID", r.PathValue("id"))
		_, _ = w.Write([]byte("item"))
	})
	for _, method := range []string{"GET", "HEAD", "OPTIONS", "POST"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, "/items/42", nil))
		want := http.StatusOK
		if method == "OPTIONS" || method == "POST" {
			want = http.StatusMethodNotAllowed
		}
		if w.Code != want {
			t.Fatalf("%s: got %d want %d", method, w.Code, want)
		}
		if want == http.StatusMethodNotAllowed && w.Header().Get("Allow") != "GET, HEAD" {
			t.Fatalf("%s: Allow = %q", method, w.Header().Get("Allow"))
		}
		t.Logf("%s: status=%d Allow=%q recorder-body=%q", method, w.Code, w.Header().Get("Allow"), w.Body.String())
	}
}

func TestServeMuxRejectsNancyPatterns(t *testing.T) {
	for _, pattern := range []string{"GET /items/{id:int}", "GET /items/{id?}", "GET /files/{path...}/edit", "GET /files/{name}.{ext}"} {
		t.Run(pattern, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected registration panic for %q", pattern)
				}
			}()
			http.NewServeMux().HandleFunc(pattern, func(http.ResponseWriter, *http.Request) {})
		})
	}
}

func TestServeMuxRejectsOverlappingNonSubsetRoutes(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /a/{x}", func(http.ResponseWriter, *http.Request) {})
	defer func() {
		if recover() == nil {
			t.Fatal("expected overlap registration panic")
		}
	}()
	mux.HandleFunc("GET /{x}/b", func(http.ResponseWriter, *http.Request) {})
}

func TestServeMuxExplicitHeadWins(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("X-Route", "GET") })
	mux.HandleFunc("HEAD /", func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("X-Route", "HEAD") })
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("HEAD", "/", nil))
	if got := w.Header().Get("X-Route"); got != "HEAD" {
		t.Fatalf("selected %q", got)
	}
}

func TestReturnAdapterErgonomics(t *testing.T) {
	// Go's function types are invariant: func() string is not func() any.
	var handler any = func() string { return "Hello" }
	if _, ok := handler.(func() any); ok {
		t.Fatal("unexpected covariant return conversion")
	}
	if got := adapt(func() string { return "Hello" })(); got != "Hello" {
		t.Fatalf("adapted return = %v", got)
	}
}

func adapt[T any](f func() T) func() any {
	return func() any { return f() }
}
