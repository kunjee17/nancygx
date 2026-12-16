package nancygx

import (
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

type pathSegment struct{ escaped, decoded string }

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

func requestPath(request *http.Request) ([]pathSegment, bool) {
	// net/http rejects malformed escapes at the host boundary. Check the original
	// origin-form target too for requests dispatched directly in memory, before
	// EscapedPath can sanitize a malformed percent sign from a synthetic URL.
	if strings.HasPrefix(request.RequestURI, "/") {
		raw, _, _ := strings.Cut(request.RequestURI, "?")
		if decoded, err := url.PathUnescape(raw); err != nil || !utf8.ValidString(decoded) {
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
