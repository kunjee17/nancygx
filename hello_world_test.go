package nancygx_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	nancy "github.com/kunjee17/nancygx"
)

func request(app http.Handler, method, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w
}

// These three cases port ../nancyrx/tests/hello_world.rs through Go's standard
// handler boundary instead of Tower's Service boundary.
func TestRootReturnsHelloWorldThroughHTTPHandler(t *testing.T) {
	app := nancy.New("/").Get("/", func() string { return "Hello, world!\n" })
	response := request(app, "GET", "/")
	if response.Code != http.StatusOK || response.Body.String() != "Hello, world!\n" {
		t.Fatalf("got %d %q", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
}

func TestUnknownPathReturnsNotFound(t *testing.T) {
	app := nancy.New("/").Get("/", func() string { return "Hello, world!\n" })
	response := request(app, "GET", "/missing")
	if response.Code != http.StatusNotFound || response.Body.String() != "Not found\n" {
		t.Fatalf("got %d %q", response.Code, response.Body.String())
	}
}

func TestUnsupportedMethodAdvertisesGet(t *testing.T) {
	app := nancy.New("/").Get("/", func() string { return "Hello, world!\n" })
	response := request(app, "POST", "/")
	if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != "GET" || response.Body.String() != "Method not allowed\n" {
		t.Fatalf("got %d %v %q", response.Code, response.Header(), response.Body.String())
	}
}
