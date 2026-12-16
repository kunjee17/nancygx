package nancygx

import (
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"
)

type PathPolicy uint8

const (
	StrictPath PathPolicy = iota
	NancyPath
)

type RoutingConfig struct {
	IgnoreCase                       bool
	PathPolicy                       PathPolicy
	AllowOverlaps                    bool
	ExplicitHeadRouting              bool
	DisableMethodNotAllowedResponses bool
}

func (n *Nancy) Routing() RoutingConfig { return n.config }
func (n *Nancy) WithRouting(c RoutingConfig) *Nancy {
	if c.PathPolicy > NancyPath {
		panic(fmt.Errorf("%w: invalid path policy", ErrInvalidRegistration))
	}
	s := n.Clone()
	s.config = c
	s.configuration = n.configuration.clone()
	b := s.configuration[reflect.TypeFor[RoutingConfig]()]
	b.value = ValueOf(c)
	b.explicit = true
	s.configuration[reflect.TypeFor[RoutingConfig]()] = b
	s.explicitHead = c.ExplicitHeadRouting
	s.disableMethodNotAllowed = c.DisableMethodNotAllowedResponses
	s.rebuildRouting()
	return s
}

type RouteConflict struct {
	First, Second Route
	Reason        string
}

func (n *Nancy) RouteConflicts() []RouteConflict {
	return append([]RouteConflict(nil), n.cache.conflicts...)
}

type moduleOwner struct{ marker byte }

// routingOwner follows module declaration order independently of route positions.
type routingOwner struct {
	id     string
	origin *moduleOwner
}

func (n *Nancy) ownerCatalog() []routingOwner {
	out := make([]routingOwner, 1, len(n.includedOwners)+1)
	out[0] = routingOwner{n.id, n.owner}
	return append(out, n.includedOwners...)
}
func (n *Nancy) ownerOrdinals() map[any]int {
	owners := make(map[any]int)
	for _, owner := range n.ownerCatalog() {
		key := n.ownerKey(owner.id, owner.origin)
		if _, exists := owners[key]; !exists {
			owners[key] = len(owners)
		}
	}
	return owners
}

type cachedRoute struct {
	index, owner, local int
	pattern             routePattern
}
type routingCache struct {
	methods   map[string][]cachedRoute
	conflicts []RouteConflict
}

func (n *Nancy) rebuildRouting() {
	c := routingCache{methods: make(map[string][]cachedRoute)}
	owners := n.ownerOrdinals()
	counts := map[any]int{}
	for i, r := range n.routes {
		key := n.ownerKey(r.ModuleID, r.owner)
		ordinal := owners[key]
		p := n.policyPattern(r.pattern)
		entry := cachedRoute{i, ordinal, counts[key], p}
		counts[key]++
		c.methods[r.Method] = append(c.methods[r.Method], entry)
		for j := 0; j < i; j++ {
			a := n.routes[j]
			if a.Method != r.Method {
				continue
			}
			ap := n.policyPattern(a.pattern)
			if a.Path != r.Path && !(ap.literals == p.literals && ap.overlaps(p)) {
				continue
			}
			conflict := RouteConflict{a.Route, r.Route, "same method and exact or basic overlapping route shape"}
			c.conflicts = append(c.conflicts, conflict)
			if !n.config.AllowOverlaps && a.predicate == nil && r.predicate == nil {
				kind := "ambiguous " + r.Method + " routes"
				if a.Path == r.Path {
					kind = "duplicate " + r.Method + " route"
				}
				panic(fmt.Errorf("%w: %s %q (module %q) conflicts with %q (module %q); use AllowOverlaps or When", ErrInvalidRegistration, kind, a.Path, a.ModuleID, r.Path, r.ModuleID))
			}
		}
	}
	n.cache = c
}
func (n *Nancy) ownerKey(id string, owner *moduleOwner) any {
	if id != "" {
		return id
	}
	return owner
}
func (n *Nancy) policyPattern(p routePattern) routePattern {
	p.segments = append([]segment(nil), p.segments...)
	for i := range p.segments {
		s := &p.segments[i]
		s.ignoreCase = n.config.IgnoreCase
		s.decodedPath = n.config.PathPolicy == NancyPath
		if s.composite {
			s.expression = compositePolicyExpression(*s)
		}
		if s.expression == nil && s.name == "" {
			if n.config.PathPolicy == NancyPath {
				v, err := url.PathUnescape(s.literal)
				if err != nil {
					panic(fmt.Errorf("%w: malformed literal", ErrInvalidRegistration))
				}
				s.literal = v
			} else if n.config.IgnoreCase {
				s.literal = unicodeLiteral(s.literal)
			}
		}
	}
	if n.config.PathPolicy == NancyPath {
		out := p.segments[:0]
		for i, s := range p.segments {
			if i == 0 || s.countsAsNode() {
				out = append(out, s)
			}
		}
		p.segments = out
		p.literals = 0
		for _, s := range out {
			if s.expression == nil && s.name == "" {
				p.literals++
			}
		}
	}
	return p
}

// Decode only non-ASCII escaped runs, preserving escaped ASCII origin.
func unicodeLiteral(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '%' || i+2 >= len(s) {
			b.WriteByte(s[i])
			i++
			continue
		}
		start := i
		for i+2 < len(s) && s[i] == '%' {
			i += 3
		}
		run := s[start:i]
		decoded, err := url.PathUnescape(run)
		if err != nil || !utf8.ValidString(decoded) {
			b.WriteString(run)
			continue
		}
		offset := 0
		for _, r := range decoded {
			size := utf8.RuneLen(r)
			if r < 128 {
				b.WriteString(strings.ToUpper(run[offset*3 : (offset+size)*3]))
			} else {
				b.WriteRune(r)
			}
			offset += size
		}
	}
	return b.String()
}

// Select literal representation before quoting; regex syntax never passes through a decoder.
func compositePolicyExpression(s segment) *regexp.Regexp {
	expr := "^"
	if s.ignoreCase {
		expr = "(?i)^"
	}
	for i, fragment := range s.literalFragments {
		if s.decodedPath {
			fragment, _ = url.PathUnescape(fragment)
		} else if s.ignoreCase {
			fragment = unicodeLiteral(fragment)
		}
		expr += regexp.QuoteMeta(fragment)
		if i < len(s.names) {
			expr += "(.*)"
		}
	}
	return regexp.MustCompile(expr + "$")
}
