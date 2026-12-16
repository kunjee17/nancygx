package nancygx

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

type segment struct {
	literal string
	name    string
}

type routePattern struct {
	segments []segment
	literals int
}

type pathSegment struct {
	escaped string
	decoded string
}

func compilePattern(path string) routePattern {
	validatePath(path, true)
	parts := strings.Split(path, "/")
	pattern := routePattern{segments: make([]segment, len(parts))}
	names := make(map[string]bool)
	for i, part := range parts {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			name := part[1 : len(part)-1]
			if !parameterNameValid(name) || names[name] {
				panic(fmt.Sprintf("nancygx: invalid or repeated capture %q in %q", name, path))
			}
			names[name] = true
			pattern.segments[i].name = name
			continue
		}
		if strings.ContainsAny(part, "{}") {
			panic(fmt.Sprintf("nancygx: invalid capture segment %q; want {name} as a whole segment", part))
		}
		pattern.segments[i].literal = (&url.URL{Path: part}).EscapedPath()
		pattern.literals++
	}
	return pattern
}

func parameterNameValid(name string) bool {
	if name == "" {
		return false
	}
	for i := range len(name) {
		c := name[i]
		if c != '_' && !(c >= 'a' && c <= 'z') && !(c >= 'A' && c <= 'Z') && !(i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

func (p routePattern) matches(path []pathSegment) bool {
	if len(p.segments) != len(path) {
		return false
	}
	for i, part := range p.segments {
		if part.name != "" {
			if path[i].escaped == "" {
				return false
			}
		} else if part.literal != path[i].escaped {
			return false
		}
	}
	return true
}

func (p routePattern) overlaps(other routePattern) bool {
	if len(p.segments) != len(other.segments) {
		return false
	}
	for i, part := range p.segments {
		second := other.segments[i]
		if part.name == "" && second.name == "" && part.literal != second.literal {
			return false
		}
		if (part.name != "" && second.name == "" && second.literal == "") ||
			(second.name != "" && part.name == "" && part.literal == "") {
			return false
		}
	}
	return true
}

func (p routePattern) params(path []pathSegment) map[string]string {
	var params map[string]string
	for i, part := range p.segments {
		if part.name != "" {
			if params == nil {
				params = make(map[string]string)
			}
			params[part.name] = path[i].decoded
		}
	}
	return params
}

func requestPath(request *http.Request) ([]pathSegment, bool) {
	// net/http rejects malformed escapes at the host boundary. Check the original
	// origin-form target too for requests dispatched directly in memory, before
	// EscapedPath can sanitize a malformed percent sign from a synthetic URL.
	if strings.HasPrefix(request.RequestURI, "/") {
		raw, _, _ := strings.Cut(request.RequestURI, "?")
		if _, err := url.PathUnescape(raw); err != nil {
			return nil, false
		}
	}
	parts := strings.Split(request.URL.EscapedPath(), "/")
	path := make([]pathSegment, len(parts))
	for i, part := range parts {
		decoded, err := url.PathUnescape(part)
		if err != nil || !utf8.ValidString(decoded) {
			return nil, false
		}
		path[i] = pathSegment{escaped: part, decoded: decoded}
	}
	return path, true
}
