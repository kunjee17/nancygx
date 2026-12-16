package nancygx_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	nancy "github.com/kunjee17/nancygx"
)

func TestHeadMapsToGetAndPreservesRepresentationMetadata(t *testing.T) {
	app := nancy.New("/").Get("/", func(c *nancy.Context) nancy.Response {
		if c.Route.Method != "GET" {
			t.Fatalf("HEAD selected %s", c.Route.Method)
		}
		return nancy.Text("Hello 雪").WithStatus(202).WithHeader("X-Original-Method", c.Request.Method)
	})
	get, head := request(app, "GET", "/"), request(app, "HEAD", "/")
	if get.Body.String() != "Hello 雪" || head.Body.Len() != 0 || head.Code != 202 || head.Header().Get("Content-Length") != "9" || head.Header().Get("X-Original-Method") != "HEAD" || head.Header().Get("Content-Type") != get.Header().Get("Content-Type") {
		t.Fatalf("HEAD response = %d %v %q", head.Code, head.Header(), head.Body.String())
	}
}

func TestExplicitHeadIsConfigurableWithoutGetFallback(t *testing.T) {
	app := nancy.New("/").Get("/", func() string { return "get" }).
		Head("/", func() nancy.Response { return nancy.Text("head").WithStatus(201).WithHeader("Content-Length", "20") })
	if got := request(app, "HEAD", "/"); got.Code != 200 || got.Header().Get("Content-Length") != "3" || got.Body.Len() != 0 {
		t.Fatalf("automatic HEAD = %d %v %q", got.Code, got.Header(), got.Body.String())
	}
	if got := request(app.ExplicitHeadRouting(true), "HEAD", "/"); got.Code != 201 || got.Header().Get("Content-Length") != "20" || got.Body.Len() != 0 {
		t.Fatalf("explicit HEAD = %d %v %q", got.Code, got.Header(), got.Body.String())
	}
	getOnly := nancy.New("/").Get("/", func() string { return "get" }).ExplicitHeadRouting(true)
	if got := request(getOnly, "HEAD", "/"); got.Code != 405 || got.Header().Get("Allow") != "GET" || got.Body.Len() != 0 {
		t.Fatalf("explicit HEAD fallback = %d %v %q", got.Code, got.Header(), got.Body.String())
	}
}

func TestOptionsAnd405AdvertiseDeclaredMethodsAcrossModules(t *testing.T) {
	app := nancy.New("/").Get("/items", func() string { return "get" }).Include(
		nancy.New("/items").Post("/", func() string { return "post" }),
		nancy.New("/").Post("/items", func() string { return "post" }).Handle("DELETE", "/items", func() string { return "delete" }),
	)
	for method, status := range map[string]int{"OPTIONS": 200, "PATCH": 405} {
		got := request(app, method, "/items")
		if got.Code != status || got.Header().Get("Allow") != "DELETE, GET, POST" {
			t.Fatalf("%s: %d %v", method, got.Code, got.Header())
		}
		if method == "OPTIONS" && got.Body.Len() != 0 {
			t.Fatal("automatic OPTIONS must have an empty body")
		}
	}
	got := request(app, "OPTIONS", "/missing")
	if got.Code != 200 || len(got.Header().Values("Allow")) != 1 || got.Header().Get("Allow") != "" || got.Body.Len() != 0 {
		t.Fatalf("unknown path OPTIONS = %d %v", got.Code, got.Header())
	}
}

func TestExplicitOptionsAndDisabled405(t *testing.T) {
	app := nancy.New("/").Get("/", func() string { return "get" }).Options("/", func() nancy.Response {
		return nancy.Text("options").WithStatus(202).WithHeader("Allow", "CUSTOM")
	})
	if got := request(app, "OPTIONS", "/"); got.Code != 202 || got.Body.String() != "options" || got.Header().Get("Allow") != "CUSTOM" {
		t.Fatalf("explicit OPTIONS = %d %v %q", got.Code, got.Header(), got.Body.String())
	}
	disabled := app.DisableMethodNotAllowedResponses(true)
	for _, method := range []string{"POST", "HEAD"} {
		// HEAD still matches GET by default, so use a POST-only application.
		if method == "HEAD" {
			disabled = nancy.New("/").Post("/", func() string { return "post" }).DisableMethodNotAllowedResponses(true)
		}
		got := request(disabled, method, "/")
		if got.Code != 404 || got.Header().Get("Allow") != "" || (method == "HEAD" && got.Body.Len() != 0) {
			t.Fatalf("disabled 405 %s = %d %v %q", method, got.Code, got.Header(), got.Body.String())
		}
	}
}

func TestNativeHTTPPreservesHelloWorldAndHeadSemantics(t *testing.T) {
	server := httptest.NewServer(nancy.New("/").Get("/", func() string { return "Hello, world!\n" }))
	defer server.Close()
	client := server.Client()
	for method, wantBody := range map[string]string{"GET": "Hello, world!\n", "HEAD": ""} {
		r, err := http.NewRequest(method, server.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != 200 || string(body) != wantBody || response.ContentLength != 14 {
			t.Fatalf("%s: status=%d body=%q length=%d", method, response.StatusCode, body, response.ContentLength)
		}
	}
}

func TestRunReportsListenErrors(t *testing.T) {
	if err := nancy.New("/").Run("not-an-address"); err == nil {
		t.Fatal("Run must return listener errors to its caller")
	}
}
