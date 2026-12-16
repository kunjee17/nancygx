package nancygx

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

type segment struct {
	decodedPath                            bool
	ignoreCase                             bool
	literal, name, fallback                string
	optional, greedy, remainder, composite bool
	expression                             *regexp.Regexp
	names                                  []string
	literalFragments                       []string
	score                                  int
	declaration                            string
	constraint                             RouteConstraint
	declarations                           []string
	constraints                            []RouteConstraint
}
type routePattern struct {
	segments []segment
	literals int
	basic    bool
}
type routeMatch struct {
	params        map[string]string
	values        Dictionary
	length, score int
}

// splitPattern retains strict empty segments and splits outside regex/constraint groups.
func splitPattern(path string) []string {
	if len(path) == 0 || len(path) > 8192 || path[0] != '/' || !utf8.ValidString(path) {
		panic("nancygx: invalid path; want an absolute route path")
	}
	var parts []string
	start, depth := 0, 0
	escaped, class := false, false
	regex := false
	var constraint constraintPatternScanner
	for i, c := range path {
		if invalidRouteCharacter(c, depth+constraint.depth) {
			panic("nancygx: invalid route character")
		}
		if !regex {
			if constraint.consume(c) || c != '/' {
				continue
			}
		}
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' {
			if depth == 0 {
				panic("nancygx: backslash outside regex")
			}
			escaped = true
			continue
		}
		if depth > 0 && c == '[' {
			class = true
		}
		if class {
			if c == ']' {
				class = false
			}
			continue
		}
		switch c {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				panic("nancygx: unbalanced regex")
			}
		case '/':
			if depth == 0 {
				parts = append(parts, path[start:i])
				start = i + 1
				regex = groupedRouteSegment(path[start:])
				constraint = constraintPatternScanner{}
			}
		}
	}
	if depth != 0 || escaped || class || constraint.unclosed() {
		panic("nancygx: unbalanced regex")
	}
	parts = append(parts, path[start:])
	if len(parts) > 256 {
		panic("nancygx: too many route segments")
	}
	return parts
}
func compilePattern(path string) routePattern {
	parts := splitPattern(path)
	p := routePattern{basic: true}
	names := map[string]bool{}
	addName := func(name string) {
		if !parameterNameValid(name) || names[name] {
			panic(fmt.Sprintf("nancygx: invalid or repeated capture %q", name))
		}
		names[name] = true
	}
	for i, part := range parts {
		s := segment{score: 10000}
		switch {
		case strings.HasPrefix(part, "(") || strings.HasPrefix(part, "^("):
			s.remainder = strings.HasPrefix(part, "^(")
			if !(strings.HasSuffix(part, ")") || (s.remainder && strings.HasSuffix(part, ")$"))) {
				panic("nancygx: invalid regex segment boundary")
			}
			if s.remainder && i != len(parts)-1 {
				panic("nancygx: remainder regex must be terminal")
			}
			s.expression = compileRouteRegex(part)
			s.score = 1000
			if s.remainder {
				s.score = 100
			}
			p.basic = false
			for _, name := range s.expression.SubexpNames() {
				if name != "" {
					addName(name)
				}
			}
		case strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") && strings.Count(part, "{") == 1:
			body := part[1 : len(part)-1]
			s = parseStandaloneCapture(body)
			if s.declaration != "" {
				p.basic = false
			}
			s.greedy = strings.HasSuffix(s.name, "*")
			s.name = strings.TrimSuffix(s.name, "*")
			addName(s.name)
			if s.declaration == "" {
				s.score = 1000
			}
			if s.greedy {
				s.score = 0
			}
			if s.optional || s.greedy {
				p.basic = false
			}
		case strings.ContainsAny(part, "{}"):
			s.composite = true
			p.basic = false
			s.score = 100
			s = compileComposite(part, addName)
		default:
			validateLiteral(part)
			if part == "" && i > 0 && i < len(parts)-1 {
				panic("nancygx: empty route segment")
			}
			s.literal = (&url.URL{Path: part}).EscapedPath()
			p.literals++
		}
		p.segments = append(p.segments, s)
	}
	return p
}
func parseCapture(body string) (string, string, bool) {
	name, fallback, optional := strings.Cut(body, "?")
	if optional && strings.ContainsAny(fallback, "?*{}:#%\\") {
		panic("nancygx: invalid default capture")
	}
	if optional && strings.HasSuffix(name, "*") {
		panic("nancygx: optional greedy capture unsupported")
	}
	return name, fallback, optional
}
func validateLiteral(s string) {
	if strings.ContainsAny(s, "?#*%\\{}") {
		panic("nancygx: invalid literal route segment")
	}
}
func compileRouteRegex(s string) *regexp.Regexp {
	// Reject .NET numeric backreferences even when Go would parse an octal escape.
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '\\' {
			i++
			if s[i] >= '1' && s[i] <= '9' {
				panic("nancygx: unsupported regex backreference")
			}
		}
	}
	re, err := regexp.Compile(s)
	if err != nil {
		panic(fmt.Sprintf("nancygx: unsupported or invalid route regex: %v", err))
	}
	return re
}
func (p routePattern) overlaps(q routePattern) bool {
	if !p.basic || !q.basic || len(p.segments) != len(q.segments) {
		return false
	}
	for i, s := range p.segments {
		t := q.segments[i]
		if s.name == "" && t.name == "" && s.literal != t.literal && !(s.ignoreCase && strings.EqualFold(s.literal, t.literal)) {
			return false
		}
		if (s.name != "" && t.name == "" && t.literal == "") || (t.name != "" && s.name == "" && s.literal == "") {
			return false
		}
	}
	return true
}

func groupedRouteSegment(part string) bool {
	return strings.HasPrefix(part, "(") || strings.HasPrefix(part, "^(")
}
func parseStandaloneCapture(body string) segment {
	s := segment{}
	if name, decl, has := strings.Cut(body, ":"); has {
		if strings.ContainsAny(name, "?*") {
			panic("nancygx: constraints require standalone nonoptional nongreedy captures")
		}
		constraintDeclaration(decl)
		s.name = name
		s.declaration = decl
		s.score = 2000
	} else {
		s.name, s.fallback, s.optional = parseCapture(body)
	}
	return s
}

func compileComposite(part string, addName func(string)) segment {
	s := segment{composite: true, score: 100}
	expr := "^"
	rest := part
	for rest != "" {
		before, after, found := strings.Cut(rest, "{")
		if strings.Contains(before, "}") {
			panic("nancygx: invalid capture in composite")
		}
		validateLiteral(before)
		literal := (&url.URL{Path: before}).EscapedPath()
		s.literalFragments = append(s.literalFragments, literal)
		expr += regexp.QuoteMeta(literal)
		if !found {
			break
		}
		body, tail, ok := strings.Cut(after, "}")
		if !ok {
			panic("nancygx: invalid capture in composite")
		}
		name, decl, has := strings.Cut(body, ":")
		if has {
			constraintDeclaration(decl)
		}
		addName(name)
		s.declarations = append(s.declarations, decl)
		s.names = append(s.names, name)
		expr += "(.*)"
		rest = tail
	}
	s.expression = compileRouteRegex(expr + "$")
	return s
}

func invalidRouteCharacter(c rune, depth int) bool {
	return (c <= ' ' && !(depth > 0 && c == ' ')) || c == 127
}
func consumeDateQuote(c rune, quote *rune) bool {
	if *quote != 0 {
		if c == *quote {
			*quote = 0
		}
		return true
	}
	if c == '\'' || c == '"' {
		*quote = c
		return true
	}
	return false
}

// Constraint groups may follow literals or earlier captures within a composite.
// Ordinary literal parentheses do not alter structural slash splitting.
type constraintPatternScanner struct {
	capture, constrained, escaped bool
	depth                         int
	quote                         rune
}

func (s *constraintPatternScanner) consume(c rune) bool {
	if s.depth > 0 {
		s.consumeArgument(c)
		return true
	}
	switch c {
	case '{':
		s.capture = true
		s.constrained = false
	case '}':
		s.capture = false
		s.constrained = false
	case ':':
		if s.capture {
			s.constrained = true
		}
	case '(':
		if s.constrained {
			s.depth = 1
			return true
		}
	}
	return false
}
func (s *constraintPatternScanner) consumeArgument(c rune) {
	if s.escaped {
		s.escaped = false
		return
	}
	if c == '\\' {
		s.escaped = true
		return
	}
	if consumeDateQuote(c, &s.quote) {
		return
	}
	switch c {
	case '(':
		s.depth++
	case ')':
		s.depth--
	}
}
func (s constraintPatternScanner) unclosed() bool { return s.depth != 0 || s.escaped || s.quote != 0 }
