package researchhttp_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nancygx.dev/research/http/app"
	"nancygx.dev/research/http/chi"
	"nancygx.dev/research/http/gin"
	"nancygx.dev/research/http/stdlib"
)

var candidates = []struct {
	name        string
	hello       func() http.Handler
	composition func(string, app.Lookup) http.Handler
}{
	{"net-http", stdlib.Hello, stdlib.Composition},
	{"chi", chi.Hello, chi.Composition},
	{"gin", gin.Hello, gin.Composition},
}

func TestHelloContract(t *testing.T) {
	for _, candidate := range candidates {
		t.Run(candidate.name, func(t *testing.T) {
			handler := candidate.hello()
			for _, tc := range []struct {
				method, path, body, allow string
				status                    int
			}{
				{http.MethodGet, "/hello", "Hello, world!\n", "", http.StatusOK},
				{http.MethodHead, "/hello", "", "", http.StatusOK},
				{http.MethodOptions, "/hello", "", "GET, HEAD, OPTIONS", http.StatusNoContent},
				{http.MethodPost, "/hello", "", "", http.StatusMethodNotAllowed},
				{http.MethodGet, "/missing", "", "", http.StatusNotFound},
			} {
				t.Run(tc.method+tc.path, func(t *testing.T) {
					recorder := httptest.NewRecorder()
					handler.ServeHTTP(recorder, httptest.NewRequest(tc.method, tc.path, nil))
					if recorder.Code != tc.status {
						t.Fatalf("status = %d, want %d", recorder.Code, tc.status)
					}
					// The native router owns dispatch-error bodies and headers.
					if tc.status < 400 {
						assertBody(t, recorder, tc.body)
						assertHeader(t, recorder, "Allow", tc.allow)
					}
					if tc.status == http.StatusOK {
						assertHeader(t, recorder, "Content-Type", "text/plain; charset=utf-8")
					}
				})
			}
		})
	}
}

func TestCompositionContract(t *testing.T) {
	for _, candidate := range candidates {
		t.Run(candidate.name, func(t *testing.T) {
			calls := 0
			handler := candidate.composition("Hi", func(_ context.Context, name string) (string, error) {
				calls++
				if name == "fail" {
					return "", errors.New("private lookup details")
				}
				return name, nil
			})
			tests := []struct {
				name, method, path, contentType, input, output, pipeline string
				allowed                                                  bool
				status, lookups                                          int
			}{
				{"ungated health", "GET", "/health", "", "", "{\"status\":\"ok\"}\n", "request,health", false, 200, 0},
				{"greeting", "GET", "/greetings/Ada", "", "", "{\"message\":\"Hi, Ada!\"}\n", "request,guard,greet", true, 200, 1},
				{"literal wins", "GET", "/greetings/featured", "", "", "{\"message\":\"Hi, world!\"}\n", "request,guard,greet", true, 200, 1},
				{"HEAD", "HEAD", "/greetings/Ada", "", "", "", "request,guard,greet", true, 200, 1},
				{"guard rejects", "GET", "/greetings/Ada", "", "", "{\"error\":\"forbidden\"}\n", "request,guard", false, 403, 0},
				{"guard precedes parsing", "POST", "/greetings", "application/json", "{", "{\"error\":\"forbidden\"}\n", "request,guard", false, 403, 0},
				{"bound JSON", "POST", "/greetings", "application/json; charset=utf-8", "{\"name\":\"Ada\"}", "{\"message\":\"Hi, Ada!\"}\n", "request,guard,greet", true, 200, 1},
				{"wrong media type", "POST", "/greetings", "text/plain", "{\"name\":\"Ada\"}", "{\"error\":\"expected application/json\"}\n", "request,guard,greet", true, 415, 0},
				{"malformed", "POST", "/greetings", "application/json", "{", "{\"error\":\"invalid JSON\"}\n", "request,guard,greet", true, 400, 0},
				{"empty", "POST", "/greetings", "application/json", "", "{\"error\":\"invalid JSON\"}\n", "request,guard,greet", true, 400, 0},
				{"unknown field", "POST", "/greetings", "application/json", "{\"name\":\"Ada\",\"extra\":true}", "{\"error\":\"invalid JSON\"}\n", "request,guard,greet", true, 400, 0},
				{"trailing JSON", "POST", "/greetings", "application/json", "{\"name\":\"Ada\"}{}", "{\"error\":\"invalid JSON\"}\n", "request,guard,greet", true, 400, 0},
				{"missing name", "POST", "/greetings", "application/json", "{}", "{\"error\":\"invalid name\"}\n", "request,guard,greet", true, 400, 0},
				{"blank name", "POST", "/greetings", "application/json", "{\"name\":\" \"}", "{\"error\":\"invalid name\"}\n", "request,guard,greet", true, 400, 0},
				{"body limit inclusive", "POST", "/greetings", "application/json", "{\"name\":\"Ada\"}" + strings.Repeat(" ", 1024-14), "{\"message\":\"Hi, Ada!\"}\n", "request,guard,greet", true, 200, 1},
				{"body limit exceeded", "POST", "/greetings", "application/json", "{\"name\":\"Ada\"}" + strings.Repeat(" ", 1025-14), "{\"error\":\"body too large\"}\n", "request,guard,greet", true, 413, 0},
				{"private lookup error", "GET", "/greetings/fail", "", "", "{\"error\":\"greeting unavailable\"}\n", "request,guard,greet", true, 500, 1},
			}
			for _, tc := range tests {
				t.Run(tc.name, func(t *testing.T) {
					before := calls
					request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.input))
					request.Header.Set("Content-Type", tc.contentType)
					if tc.allowed {
						request.Header.Set("X-Demo-Access", "allow")
					}
					if tc.name == "body limit exceeded" {
						request.ContentLength = -1
					}
					recorder := httptest.NewRecorder()
					handler.ServeHTTP(recorder, request)
					if recorder.Code != tc.status {
						t.Fatalf("status = %d, want %d", recorder.Code, tc.status)
					}
					assertBody(t, recorder, tc.output)
					assertHeader(t, recorder, "Content-Type", "application/json")
					assertHeader(t, recorder, "X-Demo-Pipeline", tc.pipeline)
					if calls-before != tc.lookups {
						t.Fatalf("lookups = %d, want %d", calls-before, tc.lookups)
					}
				})
			}
		})
	}
}

func TestCompositionCancellation(t *testing.T) {
	for _, candidate := range candidates {
		t.Run(candidate.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			started, done := make(chan struct{}), make(chan struct{})
			handler := candidate.composition("Hi", func(ctx context.Context, _ string) (string, error) {
				close(started)
				<-ctx.Done()
				return "", ctx.Err()
			})
			request := httptest.NewRequestWithContext(ctx, "GET", "/greetings/Ada", nil)
			request.Header.Set("X-Demo-Access", "allow")
			recorder := httptest.NewRecorder()
			go func() {
				defer close(done)
				handler.ServeHTTP(recorder, request)
			}()
			select {
			case <-started:
			case <-done:
				t.Fatalf("handler returned %d before lookup", recorder.Code)
			case <-time.After(time.Second):
				t.Fatal("lookup did not start")
			}
			cancel()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("greeting lookup did not observe request cancellation")
			}
			if recorder.Code != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want 503", recorder.Code)
			}
			assertBody(t, recorder, "{\"error\":\"request stopped\"}\n")
		})
	}
}

func assertBody(t *testing.T, recorder *httptest.ResponseRecorder, want string) {
	t.Helper()
	if got := recorder.Body.String(); got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
}

func assertHeader(t *testing.T, recorder *httptest.ResponseRecorder, name, want string) {
	t.Helper()
	if got := recorder.Header().Get(name); got != want {
		t.Fatalf("%s = %q, want %q", name, got, want)
	}
}
