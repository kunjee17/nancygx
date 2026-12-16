package nancygx

import (
	"fmt"
	"unicode/utf8"
)

type RoutePredicate func(*Context) (bool, error)
type RouteOption struct{ apply func(*routeOptionState) }
type routeOptionState struct {
	predicate         RoutePredicate
	name, description string
	described         bool
	metadata          RouteMetadata
}

func When(f RoutePredicate) RouteOption {
	return RouteOption{func(s *routeOptionState) {
		if f == nil || s.predicate != nil {
			panic(fmt.Errorf("%w: nil or duplicate condition", ErrInvalidRegistration))
		}
		s.predicate = f
	}}
}
func routeOptions(options []RouteOption) routeOptionState {
	var s routeOptionState
	for _, o := range options {
		if o.apply == nil {
			panic(fmt.Errorf("%w: invalid route option", ErrInvalidRegistration))
		}
		o.apply(&s)
	}
	return s
}

type RouteMatch struct {
	Params        map[string]string
	Values        Dictionary
	Length, Score int
}
type MatchNext func() (RouteMatch, bool, error)
type RouteMatcher func(*Context, Route, MatchNext) (RouteMatch, bool, error)
type RouteCandidate struct {
	Route Route
	Match RouteMatch
}
type RouteResolver func(*Context, []RouteCandidate) (int, error)

func (n *Nancy) WithMatcher(f RouteMatcher) *Nancy {
	if f == nil {
		panic(fmt.Errorf("%w: nil matcher", ErrInvalidRegistration))
	}
	s := n.Clone()
	s.matcher = f
	return s
}
func (n *Nancy) WithResolver(f RouteResolver) *Nancy {
	if f == nil {
		panic(fmt.Errorf("%w: nil resolver", ErrInvalidRegistration))
	}
	s := n.Clone()
	s.resolver = f
	return s
}
func copyMatch(m RouteMatch) RouteMatch {
	p := make(map[string]string, len(m.Params))
	v := make(Dictionary, len(m.Values))
	for k, x := range m.Params {
		p[k] = x
	}
	for k, x := range m.Values {
		v[k] = x
	}
	m.Params = p
	m.Values = v
	return m
}
func validMatch(m RouteMatch) bool {
	if m.Length < 0 || m.Length > 256 || m.Score < 0 || m.Score > 2560000 || len(m.Params) != len(m.Values) {
		return false
	}
	for k, v := range m.Params {
		if k == "" || !utf8.ValidString(k) || !utf8.ValidString(v) {
			return false
		}
		value, ok := m.Values[k]
		if !ok {
			return false
		}
		if text, ok := value.(string); ok && text != v {
			return false
		}
	}
	return true
}
