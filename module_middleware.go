package nancygx

import (
	"context"
	"net/http"
)

// Middleware wraps selected module execution using the actual transport writer.
type Middleware func(http.Handler) http.Handler
type moduleNextKey struct{}
type moduleNext func(http.ResponseWriter, *http.Request)

func compileMiddleware(items []Middleware) http.Handler {
	var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { r.Context().Value(moduleNextKey{}).(moduleNext)(w, r) })
	for i := len(items) - 1; i >= 0; i-- {
		if items[i] == nil {
			panic(ErrInvalidRegistration)
		}
		h = items[i](h)
		if h == nil {
			panic(ErrInvalidRegistration)
		}
	}
	return h
}
func (n *Nancy) Use(items ...Middleware) *Nancy {
	s := n.Clone()
	s.middleware = append(append([]Middleware(nil), n.middleware...), items...)
	s.chain = compileMiddleware(s.middleware)
	s.chainID = new(int)
	for i := range s.routes {
		if s.routes[i].local {
			s.routes[i].middleware = s.middleware
			s.routes[i].chain = s.chain
			s.routes[i].chainID = s.chainID
		}
	}
	return s
}
func runModuleChain(h http.Handler, w http.ResponseWriter, r *http.Request, next moduleNext) {
	if h == nil {
		next(w, r)
		return
	}
	h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), moduleNextKey{}, next)))
}
func (n *Nancy) buildMiddleware() *Nancy {
	s := n.Clone()
	type chainKey struct {
		owner *moduleOwner
		id    *int
	}
	chains := map[chainKey]http.Handler{}
	for i := range s.routes {
		r := &s.routes[i]
		key := chainKey{r.owner, r.chainID}
		h, ok := chains[key]
		if !ok {
			h = compileMiddleware(r.middleware)
			chains[key] = h
		}
		r.chain = h
	}
	return s
}
