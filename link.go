package nancygx

import (
	"errors"
	"mime"
	"sort"
	"strings"
)

// ErrInvalidLink identifies malformed Link metadata.
var ErrInvalidLink = errors.New("nancygx: invalid link")

// Link is an HTTP Link target and parameters. Params values must be strings or nil flags.
type Link struct {
	URI, Rel, Type, Title string
	Params                Dictionary
}

// LinkHeader serializes links in input order, preserving duplicates.
func LinkHeader(links ...Link) (string, error) {
	result := make([]string, 0, len(links))
	for _, l := range links {
		s, e := formatLink(l)
		if e != nil {
			return "", e
		}
		result = append(result, s)
	}
	return strings.Join(result, ", "), nil
}

func formatLink(l Link) (string, error) {
	uri, err := ExpandPath("", l.URI)
	if err != nil || strings.ContainsAny(uri, "<>\"") {
		return "", ErrInvalidLink
	}
	rel := strings.TrimPrefix(l.Rel, "http://www.iana.org/assignments/relation/")
	if !validRelation(rel) {
		return "", ErrInvalidLink
	}
	if l.Type != "" {
		if _, _, err := mime.ParseMediaType(l.Type); err != nil || !strings.Contains(l.Type, "/") {
			return "", ErrInvalidLink
		}
	}
	params := Dictionary{}
	if l.Type != "" {
		params["type"] = l.Type
	}
	if l.Title != "" {
		params["title"] = l.Title
	}
	seen := map[string]bool{"rel": true, "type": true, "title": true}
	for k, v := range l.Params {
		key := strings.ToLower(k)
		if !headerNameValid(k) || seen[key] {
			return "", ErrInvalidLink
		}
		seen[key] = true
		params[k] = v
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	s := "<" + uri + ">; rel=" + quoteLink(rel)
	for _, k := range keys {
		s += "; " + k
		if params[k] == nil {
			continue
		}
		v, ok := params[k].(string)
		if !ok || unsafeURLText(strings.ReplaceAll(v, "\\", "")) {
			return "", ErrInvalidLink
		}
		s += "=" + quoteLink(v)
	}
	return s, nil
}

func validRelation(rel string) bool {
	if rel == "" || strings.ContainsAny(rel, " \t\r\n") {
		return false
	}
	if headerNameValid(rel) {
		return true
	}
	u, e := parseReference(rel)
	return e == nil && u.IsAbs()
}
func quoteLink(s string) string {
	return "\"" + strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(s) + "\""
}
