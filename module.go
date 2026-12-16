package nancygx

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"unicode"
	"unicode/utf8"
)

var ErrInvalidModule = errors.New("nancygx: invalid module")
var ErrDuplicateModule = errors.New("nancygx: duplicate module")
var ErrInvalidRegistration = errors.New("nancygx: invalid registration")

// ModuleInfo is an independent module metadata snapshot.
type ModuleInfo struct {
	ID, Prefix string
	Routes     []Route
}

// StateFactory creates fresh mutable state for the selected module request.
type StateFactory func(*Context) (any, error)

func validID(id string) bool {
	if id == "" || !utf8.ValidString(id) {
		return false
	}
	for _, r := range id {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func requireID(id string) {
	if !validID(id) {
		panic(fmt.Errorf("%w: explicit ID must be nonempty UTF-8 without whitespace or controls", ErrInvalidModule))
	}
}

// Clone copies registration metadata; captured application values remain caller-owned.
func (n *Nancy) Clone() *Nancy {
	s := *n
	s.routes = append([]route(nil), n.routes...)
	s.includedOwners = append([]routingOwner(nil), n.includedOwners...)
	s.before = append([]BeforeHook(nil), n.before...)
	s.modules = make([]ModuleInfo, len(n.modules))
	for i, m := range n.modules {
		s.modules[i] = m
		s.modules[i].Routes = append([]Route(nil), m.Routes...)
	}
	return &s
}

// WithID names only the local module and its earlier and future routes.
func (n *Nancy) WithID(id string) *Nancy {
	requireID(id)
	if id == n.id {
		return n.Clone()
	}
	for _, m := range n.modules {
		if m.ID == id {
			panic(fmt.Errorf("%w: %q", ErrDuplicateModule, id))
		}
	}
	s := n.Clone()
	s.id = id
	s.providers = append([]MetadataModule(nil), n.providers...)
	for i := range s.providers {
		if s.providers[i].ModuleID == n.id {
			s.providers[i].ModuleID = id
		}
	}
	for i := range s.routes {
		if s.routes[i].local {
			s.routes[i].ModuleID = id
			s.routes[i].Metadata = s.routes[i].baseMetadata
			s.compileMetadata(&s.routes[i], s.providers)
		}
	}
	s.rebuildRouting()
	return s
}
func (n *Nancy) ID() string     { return n.id }
func (n *Nancy) Prefix() string { return n.prefix }
func (n *Nancy) Routes() []Route {
	r := make([]Route, len(n.routes))
	for i, v := range n.routes {
		r[i] = v.Route
	}
	return r
}
func (n *Nancy) Modules() []ModuleInfo {
	local := ModuleInfo{ID: n.id, Prefix: n.prefix}
	for _, r := range n.routes {
		if r.local {
			local.Routes = append(local.Routes, r.Route)
		}
	}
	out := []ModuleInfo{local}
	for i, m := range n.modules {
		m.Routes = nil
		for _, r := range n.routes {
			if !r.local && r.ModuleID == m.ID && r.Module == m.Prefix && (m.ID != "" || r.owner == n.includedOwners[i].origin) {
				m.Routes = append(m.Routes, r.Route)
			}
		}
		out = append(out, m)
	}
	return out
}

// WithState configures this module without changing independently included modules.
func (n *Nancy) WithState(f StateFactory) *Nancy {
	if f == nil {
		panic(fmt.Errorf("%w: nil state factory", ErrInvalidModule))
	}
	s := n.Clone()
	s.state = f
	for i := range s.routes {
		if s.routes[i].local {
			s.routes[i].state = f
		}
	}
	return s
}

type stateOverridesKey struct{}

// WithStateOverride copies request metadata. A present nil skips the factory.
func WithStateOverride(r *http.Request, id string, value any) *http.Request {
	requireID(id)
	old, _ := r.Context().Value(stateOverridesKey{}).(map[string]any)
	next := make(map[string]any, len(old)+1)
	for k, v := range old {
		next[k] = v
	}
	next[id] = value
	return r.Clone(context.WithValue(r.Context(), stateOverridesKey{}, next))
}

// ManagedStateFactory returns selected module state and its explicit cleanup.
type ManagedStateFactory func(*Context) (any, Cleanup, error)

func (n *Nancy) WithManagedState(f ManagedStateFactory) *Nancy {
	if f == nil {
		panic(ErrInvalidModule)
	}
	return n.WithState(func(c *Context) (any, error) {
		v, cleanup, err := f(c)
		if cleanup != nil {
			if e := c.DeferCleanup(cleanup); e != nil {
				err = errors.Join(err, e, safeLifecycle(func() error { return cleanup(c.Request.Context()) }))
			}
		}
		return v, err
	})
}
