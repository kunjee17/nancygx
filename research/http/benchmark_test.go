package researchhttp_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var benchmarkHandler http.Handler

func BenchmarkConstruction(b *testing.B) {
	for _, candidate := range candidates {
		b.Run(candidate.name+"/hello", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchmarkHandler = candidate.hello()
			}
		})
		b.Run(candidate.name+"/composition", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchmarkHandler = candidate.composition("Hello", nil)
			}
		})
	}
}

func BenchmarkRequest(b *testing.B) {
	for _, candidate := range candidates {
		hello := candidate.hello()
		composition := candidate.composition("Hello", nil)
		b.Run(candidate.name+"/hello", func(b *testing.B) {
			benchmarkRequest(b, hello, "GET", "/hello", "", false)
		})
		b.Run(candidate.name+"/greet", func(b *testing.B) {
			benchmarkRequest(b, composition, "GET", "/greetings/Ada", "", true)
		})
		b.Run(candidate.name+"/bind", func(b *testing.B) {
			benchmarkRequest(b, composition, "POST", "/greetings", `{"name":"Ada"}`, true)
		})
	}
}

func benchmarkRequest(b *testing.B, handler http.Handler, method, path, body string, guarded bool) {
	b.Helper()
	b.ReportAllocs()
	for b.Loop() {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		if guarded {
			request.Header.Set("X-Demo-Access", "allow")
		}
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			b.Fatalf("request returned %d", recorder.Code)
		}
	}
}
