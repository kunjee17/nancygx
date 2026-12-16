package nancygx

import (
	"fmt"
	"net/http"
	"reflect"
)

// BeforeHook runs after route selection. Nil continues; a response skips later
// hooks and the handler. Hooks may inspect or change this request's context.
type BeforeHook func(*Context) *Response

// Route describes a selected route, independently of the request method. For
// example, an automatic HEAD request selects a GET route.
type Route struct {
	Name, Description string
	Metadata          RouteMetadata
	Method            string
	Path              string
	Module            string
	ModuleID          string
}

type handler func(*Context) (Response, error)

// compileHandler accepts deliberately limited, documented signatures. Reflection
// only detects nil functions at registration; requests use ordinary typed calls.
func compileHandler(value any) handler {
	if value == nil || (reflect.TypeOf(value).Kind() == reflect.Func && reflect.ValueOf(value).IsNil()) {
		panic("nancygx: handler must not be nil")
	}
	switch f := value.(type) {
	case func() string:
		return func(*Context) (Response, error) { return Text(f()), nil }
	case func(*Context) string:
		return func(c *Context) (Response, error) { return Text(f(c)), nil }
	case func() (string, error):
		return func(*Context) (Response, error) { body, err := f(); return Text(body), err }
	case func(*Context) (string, error):
		return func(c *Context) (Response, error) { body, err := f(c); return Text(body), err }
	case func() []byte:
		return func(*Context) (Response, error) { return Bytes(f()), nil }
	case func(*Context) []byte:
		return func(c *Context) (Response, error) { return Bytes(f(c)), nil }
	case func() Response:
		return func(*Context) (Response, error) { return f(), nil }
	case func(*Context) Response:
		return func(c *Context) (Response, error) { return f(c), nil }
	case func() (Response, error):
		return func(*Context) (Response, error) { return f() }
	case func(*Context) (Response, error):
		return f
	default:
		panic(fmt.Sprintf("nancygx: unsupported handler %T; want func([*nancygx.Context]) string, []byte or Response; string and Response may also return error", value))
	}
}

func invoke(h handler, before []BeforeHook, c *Context) (result Response) {
	return invokeState(h, before, c, nil)
}

func invokeState(h handler, before []BeforeHook, c *Context, state StateFactory) (result Response) {
	defer func() {
		if failure := recover(); failure != nil {
			if failure == http.ErrAbortHandler {
				panic(failure)
			}
			result = Status(http.StatusInternalServerError)
		}
		result = c.finalResponse(result)
	}()
	if state != nil {
		value, err := state(c)
		if err != nil {
			return Status(http.StatusInternalServerError)
		}
		c.ModuleState = value
	}
	for _, hook := range before {
		if response := hook(c); response != nil {
			return *response
		}
	}
	response, err := h(c)
	if err != nil {
		return Status(http.StatusInternalServerError)
	}
	return response
}
