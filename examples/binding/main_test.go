package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBindingExamples(t *testing.T) {
	app := application()
	for _, tc := range []struct{ path, media, body, want string }{{"/users", "application/json", `{"FirstName":"Ada","LastName":"Lovelace"}`, "Ada Lovelace"}, {"/messages", "application/x-message", "hello", "hello"}, {"/products", "application/x-www-form-urlencoded", "display_name=Widget&Code=ab", "Widget:AB"}} {
		r := httptest.NewRequest("POST", tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", tc.media)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.String() != tc.want {
			t.Fatalf("%s: %d %q", tc.path, w.Code, w.Body.String())
		}
	}
}
