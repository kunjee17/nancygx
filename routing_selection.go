package nancygx

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"unicode/utf8"
)

type selectionCandidate struct {
	entry cachedRoute
	match RouteMatch
}

func routingRecover(err *error) {
	if p := recover(); p != nil {
		if p == http.ErrAbortHandler {
			panic(p)
		}
		*err = fmt.Errorf("nancygx: routing callback panic")
	}
}
func (n *Nancy) candidateMatch(request *http.Request, e cachedRoute, path []pathSegment) (m RouteMatch, ok bool, err error) {
	defer routingRecover(&err)
	next := func() (RouteMatch, bool, error) {
		m, ok, err := e.pattern.match(path)
		return RouteMatch{m.params, m.values, m.length, m.score}, ok, err
	}
	if n.matcher == nil {
		return next()
	}
	r := n.routes[e.index]
	m, ok, err = n.matcher(n.newContext(request, r.Route, make(map[string]string)), r.Route, next)
	if err == http.ErrAbortHandler {
		panic(err)
	}
	if err == nil && ok && !validMatch(m) {
		err = fmt.Errorf("nancygx: invalid matcher result")
	}
	return copyMatch(m), ok, err
}
func (n *Nancy) candidates(request *http.Request, method string, path []pathSegment) ([]selectionCandidate, error) {
	var out []selectionCandidate
	for _, e := range n.cache.methods[method] {
		m, ok, err := n.candidateMatch(request, e, path)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, selectionCandidate{e, m})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.match.Length != b.match.Length {
			return a.match.Length > b.match.Length
		}
		if a.match.Score != b.match.Score {
			return a.match.Score > b.match.Score
		}
		if a.entry.owner != b.entry.owner {
			return a.entry.owner < b.entry.owner
		}
		return a.entry.local > b.entry.local
	})
	return out, nil
}
func (n *Nancy) choose(request *http.Request, candidates []selectionCandidate) (chosen *route, c *Context, err error) {
	defer routingRecover(&err)
	for len(candidates) > 0 {
		index := 0
		if n.resolver != nil {
			public := make([]RouteCandidate, len(candidates))
			for i, v := range candidates {
				public[i] = RouteCandidate{n.routes[v.entry.index].Route, copyMatch(v.match)}
			}
			index, err = n.resolver(n.newContext(request, Route{}, make(map[string]string)), public)
			if err == http.ErrAbortHandler {
				panic(err)
			}
			if err != nil {
				return nil, nil, err
			}
			if index == -1 {
				return nil, nil, nil
			}
			if index < 0 || index >= len(candidates) {
				return nil, nil, fmt.Errorf("nancygx: invalid resolver index")
			}
		}
		v := candidates[index]
		r := &n.routes[v.entry.index]
		m := copyMatch(v.match)
		ctx := n.newContext(request, r.Route, m.Params)
		ctx.RouteValues = m.Values
		if r.predicate != nil {
			ok, e := r.predicate(ctx)
			if e == http.ErrAbortHandler {
				panic(e)
			}
			if e != nil {
				return nil, nil, e
			}
			if !ok {
				candidates = append(candidates[:index], candidates[index+1:]...)
				continue
			}
		}
		return r, ctx, nil
	}
	return nil, nil, nil
}
func (n *Nancy) routingPath(request *http.Request) ([]pathSegment, bool) {
	p, ok := requestPath(request)
	if !ok || n.config.PathPolicy == StrictPath {
		return p, ok
	}
	decoded, err := url.QueryUnescape(request.URL.EscapedPath())
	if err != nil || !utf8.ValidString(decoded) {
		return nil, false
	}
	out := []pathSegment{{}}
	for _, s := range strings.Split(decoded, "/") {
		if s != "" {
			out = append(out, pathSegment{s, s})
		}
	}
	return out, true
}
func (n *Nancy) serveRouting(w http.ResponseWriter, request *http.Request) {
	_, valid := n.routingPath(request)
	c := n.newContext(request, Route{}, make(map[string]string))
	c.scope = &requestScope{}
	a, _ := request.Context().Value(applicationKey{}).(*Application)
	c.scope.dependencies = &Scope{app: a, request: c, ctx: request.Context(), cache: &dependencyCache{}}
	if !valid {
		writeResponse(w, request.Method, c.finalResponse(Text("Bad request\n").WithStatus(400)))
		return
	}
	finished := false
	finish := func() {
		if !finished {
			finished = true
			n.finishRequest(c)
		}
	}
	defer finish()
	r, after := n.executeRequest(c)
	next := moduleNext(func(writer http.ResponseWriter, req *http.Request) {
		c.Request = req
		c.scope.dependencies.ctx = req.Context()
		if r != nil {
			after = n.moduleExecution(r, c)
		}
		n.completeResponse(c, after)
		response := *c.Response
		finish()
		writeResponse(writer, c.Request.Method, response)
	})
	if r == nil {
		next(w, c.Request)
	} else {
		runModuleChain(r.chain, w, c.Request, next)
	}
}
func (n *Nancy) methodResponse(request *http.Request, path []pathSegment) (Response, error) {
	var allowed []string
	for method := range n.cache.methods {
		matches, err := n.candidates(request, method, path)
		if err != nil {
			return Status(500), err
		}
		if len(matches) > 0 {
			allowed = append(allowed, method)
		}
	}
	sort.Strings(allowed)
	allow := strings.Join(allowed, ", ")
	if request.Method == http.MethodOptions {
		return Status(200).WithHeader("Allow", allow), nil
	}
	if len(allowed) > 0 && !n.disableMethodNotAllowed {
		return Text("Method not allowed\n").WithStatus(405).WithHeader("Allow", allow), nil
	}
	return Text("Not found\n").WithStatus(404), nil
}
