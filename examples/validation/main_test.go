package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExampleValidation(t *testing.T) {
	app, e := application()
	if e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{"/customers", "/tagged"} {
		for _, tc := range []struct {
			body string
			code int
		}{{`{"Name":"Ada","Score":5}`, 201}, {`{"Name":"","Score":11}`, 422}} {
			r := httptest.NewRequest("POST", path, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			app.ServeHTTP(w, r)
			if w.Code != tc.code {
				t.Fatal(path, w.Code, w.Body.String())
			}
		}
	}
}
