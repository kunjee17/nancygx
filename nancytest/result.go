package nancytest

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"reflect"
)

// TestingT is the minimal assertion reporter, satisfied by testing.T.
type TestingT interface {
	Helper()
	Errorf(string, ...any)
}

// Result contains handler-level evidence, not native HTTP wire validation.
type Result struct {
	Request  *http.Request
	Response *http.Response
	Recorder *httptest.ResponseRecorder
	Body     []byte
}

func (r *Result) ready(t TestingT) bool {
	if r == nil || r.Response == nil {
		t.Errorf("nancytest: nil result or response")
		return false
	}
	return true
}
func (r *Result) AssertStatus(t TestingT, want int) {
	t.Helper()
	if r.ready(t) && r.Response.StatusCode != want {
		t.Errorf("status: got %d, want %d", r.Response.StatusCode, want)
	}
}
func (r *Result) AssertBody(t TestingT, want string) {
	t.Helper()
	if r.ready(t) && string(r.Body) != want {
		t.Errorf("body: got %q, want %q", r.Body, want)
	}
}
func (r *Result) AssertBytes(t TestingT, want []byte) {
	t.Helper()
	if r.ready(t) && !bytes.Equal(r.Body, want) {
		t.Errorf("body bytes: got %v, want %v", r.Body, want)
	}
}
func (r *Result) AssertHeader(t TestingT, name, want string) {
	t.Helper()
	if r.ready(t) && r.Response.Header.Get(name) != want {
		t.Errorf("header %s: got %q, want %q", name, r.Response.Header.Get(name), want)
	}
}
func (r *Result) AssertHeaderValues(t TestingT, name string, want ...string) {
	t.Helper()
	if r.ready(t) && !reflect.DeepEqual(r.Response.Header.Values(name), want) {
		t.Errorf("header %s values: got %q, want %q", name, r.Response.Header.Values(name), want)
	}
}
