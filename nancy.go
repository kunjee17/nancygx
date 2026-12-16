package nancygx

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type route struct {
	Route
	handler handler
	pattern routePattern
	before  []BeforeHook
	state   StateFactory
	local   bool
}

// Nancy is a module and reusable HTTP application. Registration methods return
// new snapshots and panic on invalid declarations, before the server starts.
type Nancy struct {
	id                      string
	state                   StateFactory
	modules                 []ModuleInfo
	prefix                  string
	routes                  []route
	before                  []BeforeHook
	explicitHead            bool
	disableMethodNotAllowed bool
}

var _ http.Handler = (*Nancy)(nil)

// New creates a module with an absolute URL path prefix.
func New(prefix string) *Nancy {
	validatePath(prefix, false)
	return &Nancy{prefix: prefix}
}

// Handle registers a path and an HTTP method. Paths are case-sensitive and exact,
// with whole-segment named captures such as /hello/{name}. Query strings
// are ignored. Optional, constrained and greedy captures are not implemented yet.
// See the README for supported handler signatures.
func (n *Nancy) Handle(method, path string, value any) *Nancy {
	if !headerNameValid(method) {
		panic("nancygx: invalid HTTP method " + method)
	}
	validatePath(path, true)
	fullPath := path
	if n.prefix != "/" {
		fullPath = strings.TrimSuffix(n.prefix, "/") + path
	}
	return n.add(route{
		Route:   Route{Method: method, Path: fullPath, Module: n.prefix, ModuleID: n.id},
		handler: compileHandler(value), pattern: compilePattern(fullPath),
		before: n.before, state: n.state, local: true,
	})
}

// Get registers a GET route with a plain return-value handler.
func (n *Nancy) Get(path string, value any) *Nancy { return n.Handle(http.MethodGet, path, value) }

// Post registers a POST route.
func (n *Nancy) Post(path string, value any) *Nancy { return n.Handle(http.MethodPost, path, value) }

// Head registers a HEAD route, used when ExplicitHeadRouting is enabled.
func (n *Nancy) Head(path string, value any) *Nancy { return n.Handle(http.MethodHead, path, value) }

// Options registers an explicit OPTIONS route.
func (n *Nancy) Options(path string, value any) *Nancy {
	return n.Handle(http.MethodOptions, path, value)
}

// Include combines independently defined modules without rebasing their prefixes.
func (n *Nancy) Include(modules ...*Nancy) *Nancy {
	result := n.Clone()
	for _, module := range modules {
		if module == nil {
			panic(fmt.Errorf("%w: nil include", ErrInvalidModule))
		}
		for _, info := range module.Modules() {
			for _, existing := range result.Modules() {
				if info.ID != "" && info.ID == existing.ID {
					panic(fmt.Errorf("%w: %q", ErrDuplicateModule, info.ID))
				}
			}
			result.modules = append(result.modules, info)
		}
		for _, r := range module.routes {
			r.local = false
			result = result.add(r)
		}
	}

	return result
}

// Before adds a hook to this module, including routes declared earlier. Hooks
// execute in registration order and do not apply to independently included
// modules. The original snapshot is unchanged.
func (n *Nancy) Before(hook BeforeHook) *Nancy {
	if hook == nil {
		panic("nancygx: Before hook must not be nil")
	}
	snapshot := *n
	snapshot.before = append(append([]BeforeHook(nil), n.before...), hook)
	snapshot.routes = append([]route(nil), n.routes...)
	for i := range snapshot.routes {
		if snapshot.routes[i].local {
			snapshot.routes[i].before = snapshot.before
		}
	}
	return &snapshot
}

// ExplicitHeadRouting controls Nancy's HEAD policy. By default HEAD resolves to
// GET, even when a HEAD route exists. Explicit mode has no GET fallback.
// Configuration belongs to the receiving application, including its modules.
func (n *Nancy) ExplicitHeadRouting(enabled bool) *Nancy {
	copy := *n
	copy.explicitHead = enabled
	return &copy
}

// DisableMethodNotAllowedResponses makes unmatched methods return 404 instead
// of 405. Automatic OPTIONS responses remain available.
func (n *Nancy) DisableMethodNotAllowedResponses(disabled bool) *Nancy {
	copy := *n
	copy.disableMethodNotAllowed = disabled
	return &copy
}

func (n *Nancy) add(r route) *Nancy {
	for _, existing := range n.routes {
		if existing.Method == r.Method && existing.Path == r.Path {
			panic(fmt.Sprintf("nancygx: duplicate %s route %q", r.Method, r.Path))
		}
		if existing.Method == r.Method && existing.pattern.literals == r.pattern.literals && existing.pattern.overlaps(r.pattern) {
			panic(fmt.Sprintf("nancygx: ambiguous %s routes %q and %q", r.Method, existing.Path, r.Path))
		}
	}
	snapshot := *n
	snapshot.routes = make([]route, len(n.routes), len(n.routes)+1)
	copy(snapshot.routes, n.routes)
	snapshot.routes = append(snapshot.routes, r)
	return &snapshot
}

// ServeHTTP dispatches a request without requiring a listener or a host wrapper.
func (n *Nancy) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	method := request.Method
	if method == http.MethodHead && !n.explicitHead {
		method = http.MethodGet
	}
	path, valid := requestPath(request)
	if !valid {
		writeResponse(w, request.Method, Text("Bad request\n").WithStatus(http.StatusBadRequest))
		return
	}
	allowed := make(map[string]bool)
	var selected *route
	for i := range n.routes {
		r := &n.routes[i]
		if !r.pattern.matches(path) {
			continue
		}
		allowed[r.Method] = true
		if r.Method == method && (selected == nil || r.pattern.literals > selected.pattern.literals) {
			selected = r
		}
	}
	if selected != nil {
		c := newContext(request, selected.Route, selected.pattern.params(path))
		writeResponse(w, request.Method, invokeWithState(selected, c))
		return
	}
	methods := make([]string, 0, len(allowed))
	for method := range allowed {
		methods = append(methods, method)
	}
	sort.Strings(methods)
	allow := strings.Join(methods, ", ")
	if method == http.MethodOptions {
		writeResponse(w, request.Method, Status(http.StatusOK).WithHeader("Allow", allow))
		return
	}
	if len(allowed) > 0 && !n.disableMethodNotAllowed {
		writeResponse(w, request.Method, Text("Method not allowed\n").WithStatus(http.StatusMethodNotAllowed).WithHeader("Allow", allow))
		return
	}
	writeResponse(w, request.Method, Text("Not found\n").WithStatus(http.StatusNotFound))
}

// Run serves an application using the standard HTTP server. For shutdown, TLS or
// middleware, use Nancy as the Handler of an application-owned http.Server.
func (n *Nancy) Run(address string) error {
	server := &http.Server{Addr: address, Handler: n, ReadHeaderTimeout: 5 * time.Second}
	return server.ListenAndServe()
}

func validatePath(path string, captures bool) {
	invalid := !utf8.ValidString(path)
	for _, c := range path {
		invalid = invalid || c <= ' ' || c == 127
	}
	if invalid || path == "" || path[0] != '/' || strings.ContainsAny(path, "?#*%\\") || strings.Contains(path, "//") || (!captures && strings.ContainsAny(path, "{}")) {
		panic(fmt.Sprintf("nancygx: invalid path %q; want an absolute path without query or fragment", path))
	}
}
