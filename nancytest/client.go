// Package nancytest exercises standard http.Handlers in memory without panic recovery.
package nancytest

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
)

var ErrInvalidRequest = errors.New("nancytest: invalid request")

// Client can be reused concurrently when its handler supports concurrent requests.
type Client struct{ handler http.Handler }

// New panics actionably for nil handlers, including typed nils.
func New(h http.Handler) *Client {
	if h == nil || nilValue(h) {
		panic("nancytest.New: non-nil http.Handler required")
	}
	return &Client{handler: h}
}
func nilValue(v any) bool {
	r := reflect.ValueOf(v)
	switch r.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return r.IsNil()
	}
	return false
}

// Do dispatches once. The caller owns the raw request and its body.
// Panics from the handler propagate to the caller.
func (c *Client) Do(r *http.Request) (*Result, error) {
	if r == nil || r.URL == nil {
		return nil, fmt.Errorf("%w: non-nil request and URL required", ErrInvalidRequest)
	}
	recorder := httptest.NewRecorder()
	c.handler.ServeHTTP(recorder, r)
	return &Result{Request: r, Response: recorder.Result(), Recorder: recorder, Body: append([]byte(nil), recorder.Body.Bytes()...)}, nil
}
