package nancytest

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	nancy "github.com/kunjee17/nancygx"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// RequestBuilder is an immutable request configuration. Each Do creates a fresh body.
// Values stored with State retain caller ownership.
type RequestBuilder struct {
	client              *Client
	method, target      string
	header              http.Header
	body                []byte
	ctx                 context.Context
	secure              *bool
	dependencyOverrides []func(*http.Request) *http.Request
	state               map[string]any
	err                 error
}

func (c *Client) Request(method, target string) *RequestBuilder {
	return &RequestBuilder{client: c, method: method, target: target, header: make(http.Header), ctx: context.Background(), state: make(map[string]any)}
}
func (b *RequestBuilder) clone() *RequestBuilder {
	n := *b
	n.header = b.header.Clone()
	n.body = append([]byte(nil), b.body...)
	n.state = make(map[string]any, len(b.state))
	for k, v := range b.state {
		n.state[k] = v
	}
	return &n
}
func (b *RequestBuilder) Header(name, value string) *RequestBuilder {
	n := b.clone()
	n.header.Add(name, value)
	return n
}
func (b *RequestBuilder) Query(name, value string) *RequestBuilder {
	n := b.clone()
	sep := "?"
	if strings.Contains(n.target, "?") {
		sep = "&"
	}
	n.target += sep + url.QueryEscape(name) + "=" + url.QueryEscape(value)
	return n
}
func (b *RequestBuilder) Body(body []byte) *RequestBuilder {
	n := b.clone()
	n.body = append([]byte(nil), body...)
	return n
}
func (b *RequestBuilder) Cookie(cookie *http.Cookie) *RequestBuilder {
	n := b.clone()
	if cookie == nil {
		n.err = fmt.Errorf("%w: nil cookie", ErrInvalidRequest)
		return n
	}
	c := *cookie
	if err := c.Valid(); err != nil {
		n.err = fmt.Errorf("%w: invalid cookie", ErrInvalidRequest)
		return n
	}
	formatted := &http.Request{Header: make(http.Header)}
	formatted.AddCookie(&c)
	n.header.Add("Cookie", formatted.Header.Get("Cookie"))
	return n
}
func (b *RequestBuilder) Secure(secure bool) *RequestBuilder {
	n := b.clone()
	n.secure = &secure
	return n
}
func (b *RequestBuilder) Context(ctx context.Context) *RequestBuilder {
	n := b.clone()
	if ctx == nil {
		n.err = fmt.Errorf("%w: nil context", ErrInvalidRequest)
	} else {
		n.ctx = ctx
	}
	return n
}
func (b *RequestBuilder) State(id string, value any) *RequestBuilder {
	n := b.clone()
	if id == "" || !utf8.ValidString(id) || strings.ContainsFunc(id, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) {
		n.err = fmt.Errorf("%w: invalid module ID", ErrInvalidRequest)
	}
	n.state[id] = value
	return n
}
func (b *RequestBuilder) Do() (*Result, error) {
	if b.method == "" {
		return nil, fmt.Errorf("%w: empty method", ErrInvalidRequest)
	}
	if b.err != nil {
		return nil, b.err
	}
	r, err := http.NewRequestWithContext(b.ctx, b.method, b.target, bytes.NewReader(b.body))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidRequest, err)
	}
	if b.target == "" || r.URL.Fragment != "" || (r.URL.Scheme != "" && r.URL.Scheme != "http" && r.URL.Scheme != "https") || (r.URL.Host == "" && !strings.HasPrefix(b.target, "/")) {
		return nil, fmt.Errorf("%w: invalid target", ErrInvalidRequest)
	}
	r.RequestURI = b.target
	r.Header = b.header.Clone()
	hosts := r.Header.Values("Host")
	if len(hosts) > 0 {
		for _, h := range hosts {
			if h != hosts[0] {
				return nil, fmt.Errorf("%w: conflicting Host values", ErrInvalidRequest)
			}
		}
		r.Host = hosts[0]
		r.Header.Del("Host")
	}
	secure := r.URL.Scheme == "https"
	if b.secure != nil {
		secure = *b.secure
	}
	if secure {
		r.URL.Scheme = "https"
		r.TLS = &tls.ConnectionState{HandshakeComplete: true}
	} else {
		r.URL.Scheme = "http"
		r.TLS = nil
	}
	for k, v := range b.state {
		r = nancy.WithStateOverride(r, k, v)
	}
	for _, override := range b.dependencyOverrides {
		r = override(r)
	}
	return b.client.Do(r)
}

// WithDependency copies the builder and borrows a request-local override.
func WithDependency[T any](b *RequestBuilder, v T) *RequestBuilder {
	n := b.clone()
	n.dependencyOverrides = append(append([]func(*http.Request) *http.Request(nil), b.dependencyOverrides...), func(r *http.Request) *http.Request { return nancy.WithDependencyOverride(r, v) })
	return n
}
