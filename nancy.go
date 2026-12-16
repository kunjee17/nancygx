package nancygx

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

type route struct {
	Route
	handler      handler
	pattern      routePattern
	before       []BeforeHook
	state        StateFactory
	local        bool
	owner        *moduleOwner
	predicate    RoutePredicate
	baseMetadata RouteMetadata
}

// Nancy is a module and reusable HTTP application. Registration methods return
// new snapshots and panic on invalid declarations, before the server starts.
type Nancy struct {
	providers               []MetadataModule
	owner                   *moduleOwner
	includedOwners          []routingOwner
	config                  RoutingConfig
	matcher                 RouteMatcher
	resolver                RouteResolver
	cache                   routingCache
	constraints             map[string]ConstraintFactory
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
	compilePattern(prefix)
	return &Nancy{prefix: prefix, owner: &moduleOwner{}}
}

// Handle registers a path and an HTTP method. Paths are case-sensitive and exact,
// with named, optional, default, greedy, composite and regex captures. Query strings
// are ignored. See docs/routing.md for grammar and regex dialect.
// See the README for supported handler signatures.
func (n *Nancy) Handle(method, path string, value any, options ...RouteOption) *Nancy {
	if !headerNameValid(method) {
		panic("nancygx: invalid HTTP method " + method)
	}
	if path == "" || path[0] != '/' {
		panic("nancygx: invalid path; want an absolute route path")
	}
	fullPath := path
	if n.prefix != "/" {
		fullPath = strings.TrimSuffix(n.prefix, "/") + path
	}
	opts := routeOptions(options)
	r := route{
		Route:   Route{Method: method, Path: fullPath, Module: n.prefix, ModuleID: n.id, Name: opts.name, Description: opts.description, Metadata: opts.metadata},
		handler: compileHandler(value), pattern: compileConstraints(fullPath, n.constraintRegistry()),
		before: n.before, state: n.state, local: true, owner: n.owner, predicate: opts.predicate, baseMetadata: opts.metadata,
	}
	n.compileMetadata(&r, n.providers)
	return n.add(r)
}

// Get registers a GET route with a plain return-value handler.
func (n *Nancy) Get(path string, value any, options ...RouteOption) *Nancy {
	return n.Handle(http.MethodGet, path, value, options...)
}

// Post registers a POST route.
func (n *Nancy) Post(path string, value any, options ...RouteOption) *Nancy {
	return n.Handle(http.MethodPost, path, value, options...)
}

// Head registers a HEAD route, used when ExplicitHeadRouting is enabled.
func (n *Nancy) Head(path string, value any, options ...RouteOption) *Nancy {
	return n.Handle(http.MethodHead, path, value, options...)
}

// Options registers an explicit OPTIONS route.
func (n *Nancy) Options(path string, value any, options ...RouteOption) *Nancy {
	return n.Handle(http.MethodOptions, path, value, options...)
}

// Include combines independently defined modules without rebasing their prefixes.
func (n *Nancy) Include(modules ...*Nancy) *Nancy {
	result := n.Clone()
	for _, module := range modules {
		if module == nil {
			panic(fmt.Errorf("%w: nil include", ErrInvalidModule))
		}
		infos := module.Modules()
		for _, info := range infos {
			for _, existing := range result.Modules() {
				if info.ID != "" && info.ID == existing.ID {
					panic(fmt.Errorf("%w: %q", ErrDuplicateModule, info.ID))
				}
			}
		}
		result.modules = append(result.modules, infos...)
		result.providers = append(append([]MetadataModule(nil), result.providers...), module.providers...)
		result.includedOwners = append(result.includedOwners, module.ownerCatalog()...)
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
	copy.config.ExplicitHeadRouting = enabled
	return &copy
}

// DisableMethodNotAllowedResponses makes unmatched methods return 404 instead
// of 405. Automatic OPTIONS responses remain available.
func (n *Nancy) DisableMethodNotAllowedResponses(disabled bool) *Nancy {
	copy := *n
	copy.disableMethodNotAllowed = disabled
	copy.config.DisableMethodNotAllowedResponses = disabled
	return &copy
}

func (n *Nancy) add(r route) *Nancy {
	snapshot := *n
	snapshot.routes = make([]route, len(n.routes), len(n.routes)+1)
	copy(snapshot.routes, n.routes)
	snapshot.routes = append(snapshot.routes, r)
	snapshot.rebuildRouting()
	return &snapshot
}

// ServeHTTP dispatches a request without requiring a listener or a host wrapper.
func (n *Nancy) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	n.serveRouting(w, request)
}

// Run serves an application using the standard HTTP server. For shutdown, TLS or
// middleware, use Nancy as the Handler of an application-owned http.Server.
func (n *Nancy) Run(address string) error {
	server := &http.Server{Addr: address, Handler: n, ReadHeaderTimeout: 5 * time.Second}
	return server.ListenAndServe()
}

// Put registers a PUT route.
func (n *Nancy) Put(path string, value any, options ...RouteOption) *Nancy {
	return n.Handle(http.MethodPut, path, value, options...)
}

// Patch registers a PATCH route.
func (n *Nancy) Patch(path string, value any, options ...RouteOption) *Nancy {
	return n.Handle(http.MethodPatch, path, value, options...)
}

// Delete registers a DELETE route.
func (n *Nancy) Delete(path string, value any, options ...RouteOption) *Nancy {
	return n.Handle(http.MethodDelete, path, value, options...)
}
