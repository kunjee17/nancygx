package nancygx_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	nancy "github.com/kunjee17/nancygx"
)

func TestResponseConversionSignatures(t *testing.T) {
	cases := []struct {
		name              string
		handler           any
		body, contentType string
		status            int
	}{
		{"string", func() string { return "hello" }, "hello", "text/plain; charset=utf-8", 200},
		{"context string", func(*nancy.Context) string { return "雪" }, "雪", "text/plain; charset=utf-8", 200},
		{"string result", func() (string, error) { return "ok", nil }, "ok", "text/plain; charset=utf-8", 200},
		{"context string result", func(*nancy.Context) (string, error) { return "ok", nil }, "ok", "text/plain; charset=utf-8", 200},
		{"bytes", func() []byte { return []byte{0, 255, 1} }, string([]byte{0, 255, 1}), "application/octet-stream", 200},
		{"context bytes", func(*nancy.Context) []byte { return []byte("bytes") }, "bytes", "application/octet-stream", 200},
		{"response", func() nancy.Response { return nancy.Text("Queued").WithStatus(202) }, "Queued", "text/plain; charset=utf-8", 202},
		{"context response", func(*nancy.Context) nancy.Response { return nancy.Status(202) }, "", "", 202},
		{"response result", func() (nancy.Response, error) { return nancy.Text("ok"), nil }, "ok", "text/plain; charset=utf-8", 200},
		{"context response result", func(*nancy.Context) (nancy.Response, error) { return nancy.Text("ok"), nil }, "ok", "text/plain; charset=utf-8", 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := request(nancy.New("/").Get("/", tc.handler), "GET", "/")
			if got.Code != tc.status || got.Body.String() != tc.body || got.Header().Get("Content-Type") != tc.contentType {
				t.Fatalf("got %d %v %q", got.Code, got.Header(), got.Body.String())
			}
		})
	}
}

func TestExplicitResponsesPreserveHeadersWithoutMutatingSharedResults(t *testing.T) {
	original := nancy.Text("Queued")
	custom := original.WithStatus(202).WithHeader("Set-Cookie", "a=1").WithHeader("Set-Cookie", "b=2").WithHeader("X-Example", "nancy")
	app := nancy.New("/").Get("/", func() nancy.Response { return custom })
	for range 2 {
		got := request(app, "GET", "/")
		if got.Code != 202 || got.Header().Get("X-Example") != "nancy" || !reflect.DeepEqual(got.Header().Values("Set-Cookie"), []string{"a=1", "b=2"}) || got.Body.String() != "Queued" {
			t.Fatalf("got %d %v %q", got.Code, got.Header(), got.Body.String())
		}
	}
	if original.Header.Get("X-Example") != "" || custom.Header.Get("Content-Length") != "" {
		t.Fatal("response headers were mutated")
	}
}

func TestErrorsAndPanicsDoNotExposeSecrets(t *testing.T) {
	secret := errors.New("secret connection string")
	for _, h := range []any{
		func() (string, error) { return "secret", secret },
		func(*nancy.Context) (string, error) { return "secret", secret },
		func() (nancy.Response, error) { return nancy.Text("secret"), secret },
		func(*nancy.Context) (nancy.Response, error) { return nancy.Text("secret"), secret },
		func() string { panic("secret panic") },
	} {
		app := nancy.New("/").Get("/", h).Get("/healthy", func() string { return "OK" })
		for _, method := range []string{"GET", "HEAD"} {
			got := request(app, method, "/")
			if got.Code != 500 || got.Body.Len() != 0 {
				t.Fatalf("error response = %d %q", got.Code, got.Body.String())
			}
		}
		if request(app, "GET", "/healthy").Body.String() != "OK" {
			t.Fatal("app stopped after error")
		}
	}
	app := nancy.New("/").Get("/", func() string { panic(http.ErrAbortHandler) })
	defer func() {
		if recover() != http.ErrAbortHandler {
			t.Fatal("ErrAbortHandler must propagate")
		}
	}()
	request(app, "GET", "/")
}

func TestBodylessResponsesAndInvalidMetadata(t *testing.T) {
	for _, code := range []int{204, 205, 304} {
		app := nancy.New("/").Get("/", func() nancy.Response {
			return nancy.Text("forbidden").WithStatus(code).WithHeader("Content-Length", "9").WithHeader("Transfer-Encoding", "chunked")
		})
		got := request(app, "GET", "/")
		if got.Code != code || got.Body.Len() != 0 || got.Header().Get("Transfer-Encoding") != "" {
			t.Fatalf("bodyless response = %d %v %q", got.Code, got.Header(), got.Body.String())
		}
		want := map[int]string{204: "", 205: "0", 304: "9"}[code]
		if got.Header().Get("Content-Length") != want {
			t.Fatalf("%d Content-Length = %q", code, got.Header().Get("Content-Length"))
		}
	}
	for _, response := range []nancy.Response{
		nancy.Status(99), nancy.Status(100), nancy.Status(600),
		nancy.Text("secret").WithHeader("bad name", "value"),
		nancy.Text("secret").WithHeader("X-Example", "a\r\nb"),
		nancy.Text("secret").WithHeader("Content-Length", "invalid"),
		nancy.Text("secret").WithHeader("Content-Length", "-1"),
		nancy.Text("secret").WithHeader("Content-Length", "+1"),
		nancy.Text("secret").WithHeader("Content-Length", "-0"),
		nancy.Text("secret").WithHeader("Content-Length", "1").WithHeader("Content-Length", "2"),
		{Header: http.Header{"Content-Type": {"text/plain"}, "content-type": {"text/html"}}},
	} {
		app := nancy.New("/").Get("/", func() nancy.Response { return response })
		got := request(app, "GET", "/")
		if got.Code != 500 || got.Body.Len() != 0 {
			t.Fatalf("invalid response = %d %q", got.Code, got.Body.String())
		}
	}
}

func TestContextPreservesStandardCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	app := nancy.New("/").Get("/", func(c *nancy.Context) (string, error) {
		return "", c.Request.Context().Err()
	})
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "/", nil).WithContext(ctx))
	if w.Code != 500 || w.Body.Len() != 0 {
		t.Fatalf("cancellation = %d %q", w.Code, w.Body.String())
	}
}

func TestResponseValidationAndConversion(t *testing.T) {
	repeated := nancy.Text("hello").WithStatus(202).WithHeader("Set-Cookie", "a").WithHeader("Set-Cookie", "b")
	for _, tc := range []struct {
		value             any
		status            int
		body, contentType string
		cookies           []string
	}{
		{nil, 200, "", "", nil}, {"hello", 200, "hello", "text/plain; charset=utf-8", nil},
		{[]byte{0, 255}, 200, string([]byte{0, 255}), "application/octet-stream", nil},
		{nancy.Response{}, 200, "", "", nil}, {&nancy.Response{}, 200, "", "", nil},
		{repeated, 202, "hello", "text/plain; charset=utf-8", []string{"a", "b"}},
		{&repeated, 202, "hello", "text/plain; charset=utf-8", []string{"a", "b"}},
		{nancy.Status(204), 204, "", "", nil}, {nancy.Status(205), 205, "", "", nil}, {nancy.Status(304), 304, "", "", nil},
	} {
		r, e := nancy.ToResponse(tc.value)
		if e != nil || r.StatusCode != tc.status || string(r.Body) != tc.body || r.Header.Get("Content-Type") != tc.contentType || !reflect.DeepEqual(r.Header.Values("Set-Cookie"), tc.cookies) {
			t.Fatalf("%T: %+v %v", tc.value, r, e)
		}
	}
	for _, code := range []int{-1, 100, 199, 600} {
		if e := nancy.Status(code).Validate(); !errors.Is(e, nancy.ErrInvalidResponse) {
			t.Fatal(code, e)
		}
	}
	for _, v := range []any{1, struct{}{}, (*nancy.Response)(nil)} {
		if _, e := nancy.ToResponse(v); !errors.Is(e, nancy.ErrUnsupportedResponse) {
			t.Fatal(v, e)
		}
	}
	original := nancy.Text("hello").WithHeader("Set-Cookie", "a").WithHeader("Set-Cookie", "b")
	r, e := nancy.ToResponse(original)
	if e != nil {
		t.Fatal(e)
	}
	r.Body[0] = 'X'
	r.Header["Set-Cookie"][0] = "X"
	if string(original.Body) != "hello" || original.Header.Values("Set-Cookie")[0] != "a" {
		t.Fatal("aliased")
	}
	for _, h := range []http.Header{{"bad name": {"secret"}}, {"X": {"secret\n"}}, {"Content-Length": {"-1"}}, {"Content-Length": {"1", "2"}}, {"X": {"a"}, "x": {"b"}}} {
		if _, e := nancy.ToResponse(nancy.Response{Header: h}); !errors.Is(e, nancy.ErrInvalidResponse) || strings.Contains(e.Error(), "secret") {
			t.Fatal(e)
		}
	}
}

func ExampleToResponse() {
	path, err := nancy.ExpandPath("/app", "~/café")
	if err != nil {
		panic(err)
	}
	header, err := nancy.LinkHeader(nancy.Link{URI: path, Rel: "up"})
	if err != nil {
		panic(err)
	}
	response, err := nancy.ToResponse(nancy.Text("hello").WithHeader("Link", header))
	if err != nil {
		panic(err)
	}
	fmt.Println(path, response.StatusCode)
	// Output: /app/caf%C3%A9 200
}
