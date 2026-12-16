package nancygx

import (
	"fmt"
	"net/http"
	"strings"
)

// RouteConstraint converts a decoded segment. Callbacks must be pure and concurrency safe.
type RouteConstraint func(string) (any, bool, error)

// ConstraintFactory runs once per constrained segment compilation. Arguments are owned copies.
type ConstraintFactory func([]string) (RouteConstraint, error)

func constraintName(name string) string {
	if name == "" {
		return ""
	}
	for i, c := range name {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || i > 0 && (c >= '0' && c <= '9' || c == '_')) {
			return ""
		}
	}
	return strings.ToLower(name)
}

// WithConstraint registers a new module-local name in an immutable snapshot.
func (n *Nancy) WithConstraint(name string, f ConstraintFactory) *Nancy {
	return n.setConstraint(name, f, false)
}

// ReplaceConstraint explicitly replaces an existing module-local constraint.
func (n *Nancy) ReplaceConstraint(name string, f ConstraintFactory) *Nancy {
	return n.setConstraint(name, f, true)
}
func (n *Nancy) setConstraint(name string, f ConstraintFactory, replace bool) *Nancy {
	name = constraintName(name)
	_, exists := n.constraintRegistry()[name]
	if name == "" || f == nil || exists != replace {
		panic(fmt.Errorf("%w: constraint name, factory or replacement invalid", ErrInvalidRegistration))
	}
	s := n.Clone()
	s.constraints = n.constraintRegistry()
	s.constraints[name] = f
	for i := range s.routes {
		if s.routes[i].local {
			s.routes[i].pattern = compileConstraints(s.routes[i].Path, s.constraints)
		}
	}
	s.rebuildRouting()
	return s
}
func (n *Nancy) constraintRegistry() map[string]ConstraintFactory {
	m := builtInConstraints()
	for k, v := range n.constraints {
		m[k] = v
	}
	return m
}
func constraintDeclaration(text string) (string, []string) {
	name, args, has := strings.Cut(text, "(")
	name = constraintName(name)
	if name == "" {
		panic(fmt.Errorf("%w: invalid constraint declaration", ErrInvalidRegistration))
	}
	if !has {
		if strings.ContainsAny(text, ":)?*") {
			panic(fmt.Errorf("%w: chained or malformed constraint", ErrInvalidRegistration))
		}
		return name, nil
	}
	if !strings.HasSuffix(args, ")") || !validConstraintArguments(args[:len(args)-1]) {
		panic(fmt.Errorf("%w: malformed constraint arguments", ErrInvalidRegistration))
	}
	args = args[:len(args)-1]
	if args == "" {
		panic(fmt.Errorf("%w: empty constraint argument list", ErrInvalidRegistration))
	}
	return name, strings.Split(args, ",")
}
func compileConstraints(path string, registry map[string]ConstraintFactory) routePattern {
	p := compilePattern(path)
	for i := range p.segments {
		s := &p.segments[i]
		for _, decl := range s.declarations {
			if decl == "" {
				s.constraints = append(s.constraints, nil)
				continue
			}
			name, args := constraintDeclaration(decl)
			f := registry[name]
			if f == nil {
				panic(fmt.Errorf("%w: unknown constraint %q", ErrInvalidRegistration, name))
			}
			s.constraints = append(s.constraints, makeConstraint(name, f, args))
		}
		if s.declaration == "" {
			continue
		}
		name, args := constraintDeclaration(s.declaration)
		f := registry[name]
		if f == nil {
			panic(fmt.Errorf("%w: unknown constraint %q", ErrInvalidRegistration, name))
		}
		s.constraint = makeConstraint(name, f, args)
	}
	return p
}
func makeConstraint(name string, f ConstraintFactory, args []string) (c RouteConstraint) {
	defer func() {
		if recover() != nil {
			panic(fmt.Errorf("%w: constraint %q factory failed", ErrInvalidRegistration, name))
		}
	}()
	var err error
	c, err = f(append([]string(nil), args...))
	if err != nil || c == nil {
		panic(fmt.Errorf("%w: constraint %q invalid arguments or nil callback", ErrInvalidRegistration, name))
	}
	return
}
func callConstraint(c RouteConstraint, text string) (value any, matched bool, err error) {
	defer func() {
		if v := recover(); v != nil {
			if v == http.ErrAbortHandler {
				panic(v)
			}
			err = fmt.Errorf("nancygx: constraint failed")
			matched = false
		}
	}()
	value, matched, err = c(text)
	if err == http.ErrAbortHandler {
		panic(err)
	}
	return
}

func validConstraintArguments(s string) bool {
	var quote rune
	escaped := false
	for _, c := range s {
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			continue
		}
		if c == '(' || c == ')' {
			return false
		}
	}
	return quote == 0 && !escaped
}
