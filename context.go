package nancygx

import (
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"unicode/utf8"
)

// Context contains original request metadata and request-owned extension/response state.
// Request.Context carries cancellation. Application objects remain caller-owned.
type Context struct {
	errorAttempt  bool
	scope         *requestScope
	failure       error
	failureStage  string
	configuration ConfigurationSource
	ModuleState   any
	Request       *http.Request
	Route         Route
	Params        map[string]string
	RouteValues   Dictionary
	Items         Dictionary
	Response      *Response
	rawURI        string
	rawQuery      string
}

func newContext(request *http.Request, route Route, params map[string]string) *Context {
	uri := request.RequestURI
	if uri == "" {
		uri = request.URL.RequestURI()
	}
	_, query, _ := strings.Cut(uri, "?")
	values := make(Dictionary, len(params))
	for k, v := range params {
		values[k] = v
	}
	return &Context{RouteValues: values, Request: request, Route: route, Params: params, Items: make(Dictionary), rawURI: uri, rawQuery: query}
}

// Param returns a decoded route capture and its presence.
func (c *Context) Param(name string) (string, bool) { v, ok := c.Params[name]; return v, ok }

// Param converts a route capture while preserving missing-value errors.
func Param[T any](c *Context, name string) (T, error) {
	v, ok := c.Param(name)
	var zero T
	if stringTarget := reflect.TypeFor[T]().Kind() == reflect.String; stringTarget {
		return Convert[T](Value{v, ok})
	}
	if typed, present := c.RouteValues[name]; present {
		if typed == nil {
			return zero, ErrNullValue
		}
		if result, assignable := typed.(T); assignable {
			return result, nil
		}
		return Convert[T](ValueOf(typed))
	}
	return Convert[T](Value{v, ok})
}

// RawURI returns the dispatch-entry request URI, without decoding.
func (c *Context) RawURI() string { return c.rawURI }

// RawQuery returns the dispatch-entry query, without the question mark.
func (c *Context) RawQuery() string { return c.rawQuery }

// Query decodes once, preserves repetitions and returns no partial data on errors.
// It never reads the request body. Each call returns a new map and slices.
func (c *Context) Query() (Dictionary, error) {
	limit := DefaultRequestConfig().ParameterLimit
	if config, e := Config[RequestConfig](c); e == nil {
		limit = config.ParameterLimit
	}
	if queryPairLimitExceeded(c.rawQuery, limit) {
		return nil, ErrParameterLimit
	}
	values, err := url.ParseQuery(c.rawQuery)
	if err != nil {
		return nil, errors.New("nancygx: malformed query")
	}
	result := make(Dictionary, len(values))
	for key, list := range values {
		if !utf8.ValidString(key) {
			return nil, errors.New("nancygx: invalid query UTF-8")
		}
		for _, v := range list {
			if !utf8.ValidString(v) {
				return nil, errors.New("nancygx: invalid query UTF-8")
			}
		}
		result[key] = list
	}
	return result, nil
}

// Query converts a decoded query value.
func Query[T any](c *Context, name string) (T, error) {
	d, err := c.Query()
	if err != nil {
		var zero T
		return zero, err
	}
	return Convert[T](d.Lookup(name))
}
func (c *Context) finalResponse(r Response) Response {
	owned, err := ToResponse(r)
	if err != nil {
		owned, _ = ToResponse(Status(http.StatusInternalServerError))
	}
	r = owned
	c.Response = &r
	return r
}

// ErrParameterLimit reports an encoded query exceeding the application limit.
var ErrParameterLimit = errors.New("nancygx: query parameter limit exceeded")

func queryPairLimitExceeded(raw string, limit int) bool {
	count := 0
	for raw != "" {
		var field string
		field, raw, _ = strings.Cut(raw, "&")
		if field != "" {
			count++
			if count > limit {
				return true
			}
		}
	}
	return false
}
func (n *Nancy) newContext(request *http.Request, route Route, params map[string]string) *Context {
	c := newContext(request, route, params)
	base, _ := request.Context().Value(executionKey{}).(*Context)
	candidateContext(base, c)
	c.configuration = n
	return c
}
