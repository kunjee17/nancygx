package nancygx

import (
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"
)

// ErrInvalidURL identifies unsafe or malformed URL references.
var ErrInvalidURL = errors.New("nancygx: invalid URL")

// ExpandPath expands ~/ against an explicit host application base path.
// Other URI references retain their reference semantics.
func ExpandPath(basePath, input string) (string, error) {
	base, err := parseReference(basePath)
	if err != nil || base.Scheme != "" || base.Host != "" || base.RawQuery != "" || base.ForceQuery || base.Fragment != "" || strings.Contains(basePath, "#") || (basePath != "" && !strings.HasPrefix(basePath, "/")) || !safeApplicationPath(base.Path) {
		return "", ErrInvalidURL
	}
	u, err := parseReference(input)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(input, "~/") {
		if !safeApplicationPath(strings.TrimPrefix(u.Path, "~")) {
			return "", ErrInvalidURL
		}
		return ExpandPath("", strings.TrimRight(base.String(), "/")+strings.TrimPrefix(input, "~"))
	}
	return u.String(), nil
}

func safeApplicationPath(path string) bool {
	if strings.HasPrefix(path, "//") || strings.Contains(path, "\\") {
		return false
	}
	for _, s := range strings.Split(path, "/") {
		if s == "." || s == ".." {
			return false
		}
	}
	return true
}

func parseReference(input string) (*url.URL, error) {
	if !utf8.ValidString(input) || unsafeURLText(input) {
		return nil, ErrInvalidURL
	}
	decoded, err := url.PathUnescape(input)
	if err != nil || unsafeURLText(decoded) {
		return nil, ErrInvalidURL
	}
	u, err := url.Parse(input)
	if err != nil {
		return nil, ErrInvalidURL
	}
	// URL.String writes Opaque verbatim. Require caller-escaped URI characters.
	if !validOpaque(u.Opaque) {
		return nil, ErrInvalidURL
	}
	for _, c := range u.RawQuery {
		if c <= 32 || c >= 127 || strings.ContainsRune("\"<>\\", c) {
			return nil, ErrInvalidURL
		}
	}
	return u, nil
}

func unsafeURLText(s string) bool {
	for _, c := range s {
		if c < 32 || c == 127 || c == '\\' {
			return true
		}
	}
	return false
}

func validOpaque(s string) bool {
	for _, c := range s {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || strings.ContainsRune("-._~!$&'()*+,;=:@/?%", c) {
			continue
		}
		return false
	}
	return true
}
