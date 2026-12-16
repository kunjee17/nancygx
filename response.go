package nancygx

import (
	"net/http"
	"strconv"
	"strings"
)

// Response is a materialized HTTP response. A zero StatusCode means 200.
// Body and Header may be reused: dispatch copies headers and does not mutate Body.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// Text returns UTF-8 plain text, without adding a newline.
func Text(body string) Response {
	return Response{Header: http.Header{"Content-Type": {"text/plain; charset=utf-8"}}, Body: []byte(body)}
}

// Bytes returns a binary response. The caller owns the bytes and must not mutate
// them while a response is being served.
func Bytes(body []byte) Response {
	return Response{Header: http.Header{"Content-Type": {"application/octet-stream"}}, Body: body}
}

// Status returns an empty response with the given status code.
func Status(code int) Response { return Response{StatusCode: code} }

// WithStatus returns a copy with a different status code.
func (r Response) WithStatus(code int) Response {
	r.StatusCode = code
	return r
}

// WithHeader returns a copy with the additional header value. Repeated headers,
// including Set-Cookie, are preserved.
func (r Response) WithHeader(name, value string) Response {
	r.Header = r.Header.Clone()
	if r.Header == nil {
		r.Header = make(http.Header)
	}
	r.Header.Add(name, value)
	return r
}

func (r Response) valid() bool {
	// Informational responses are not final results in this materialized API.
	if r.StatusCode != 0 && (r.StatusCode < 200 || r.StatusCode > 599) {
		return false
	}
	seen := make(map[string]bool, len(r.Header))
	for name, values := range r.Header {
		if !headerNameValid(name) {
			return false
		}
		canonical := http.CanonicalHeaderKey(name)
		if seen[canonical] {
			return false
		}
		seen[canonical] = true
		for _, value := range values {
			for i := range len(value) {
				if (value[i] < 32 && value[i] != '\t') || value[i] == 127 {
					return false
				}
			}
		}
		if strings.EqualFold(name, "Content-Length") {
			if len(values) != 1 {
				return false
			}
			length, err := strconv.ParseInt(values[0], 10, 64)
			if err != nil || length < 0 || strings.Trim(values[0], "0123456789") != "" {
				return false
			}
		}
	}
	return true
}

func headerNameValid(name string) bool {
	if name == "" {
		return false
	}
	for i := range len(name) {
		c := name[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || strings.ContainsRune("!#$%&'*+-.^_`|~", rune(c))) {
			return false
		}
	}
	return true
}

func writeResponse(w http.ResponseWriter, method string, response Response) {
	if !response.valid() {
		response = Status(http.StatusInternalServerError)
	}
	code := response.StatusCode
	if code == 0 {
		code = http.StatusOK
	}
	headers := w.Header()
	for name, values := range response.Header {
		headers[http.CanonicalHeaderKey(name)] = append([]string(nil), values...)
	}
	// This API owns framing for materialized bodies. Streaming is a later slice.
	headers.Del("Transfer-Encoding")
	switch code {
	case http.StatusNoContent:
		headers.Del("Content-Length")
	case http.StatusResetContent:
		headers.Set("Content-Length", "0")
	case http.StatusNotModified:
		// An explicit representation length is allowed on 304.
	default:
		if method != http.MethodHead || headers.Get("Content-Length") == "" {
			headers.Set("Content-Length", strconv.Itoa(len(response.Body)))
		}
	}
	w.WriteHeader(code)
	if len(response.Body) > 0 && method != http.MethodHead && code != http.StatusNoContent &&
		code != http.StatusResetContent && code != http.StatusNotModified {
		_, _ = w.Write(response.Body)
	}
}
