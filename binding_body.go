package nancygx

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"reflect"
	"strings"
)

// The cache records the parser and bound, so header changes cannot reinterpret a
// consumed stream or accidentally reuse a prefix read under a different bound.
func bindingReadBody(c *Context, format string, limit int64) ([]byte, error) {
	s := c.scope
	s.bindingMu.Lock()
	defer s.bindingMu.Unlock()
	if s.bindingRead && (s.bindingFormat != format || s.bindingLimit != limit) {
		return nil, bindingFailure(BindingErrorConfiguration, "configuration", "", ErrInvalidBinding)
	}
	if !s.bindingRead {
		s.bindingRead = true
		s.bindingFormat = format
		s.bindingLimit = limit
		n := limit
		if n < math.MaxInt64 {
			n++
		}
		s.bindingReadError = bindingCallback(func() error {
			var e error
			s.bindingBody, e = io.ReadAll(io.LimitReader(bindingReader{c}, n))
			return e
		})
	}
	if e := bindingActive(c); e != nil {
		return nil, e
	}
	if s.bindingReadError == http.ErrAbortHandler {
		panic(http.ErrAbortHandler)
	}
	if e := s.bindingReadError; e != nil {
		return nil, bindingBodyError(e)
	}
	if int64(len(s.bindingBody)) > limit {
		return nil, bindingFailure(BindingErrorLimit, "limit", "", ErrBindingLimit)
	}
	return s.bindingBody, nil
}
func bindingErrorKind(e error) BindingErrorKind {
	var panicFault *bindingPanicFault
	if errors.As(e, &panicFault) {
		return BindingErrorConfiguration
	}
	if errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) {
		return BindingErrorCanceled
	}
	if errors.Is(e, ErrBindingLimit) {
		return BindingErrorLimit
	}
	if errors.Is(e, ErrInvalidConfiguration) || errors.Is(e, ErrUnsupportedBinding) {
		return BindingErrorConfiguration
	}
	return bindingTreeKind(e)
}
func bindingTreeKind(e error) BindingErrorKind {
	kind := BindingErrorInput
	if b, ok := e.(*BindingError); ok {
		if b == nil {
			return BindingErrorConfiguration
		}
		if b.Kind != BindingErrorInput {
			kind = b.Kind
		}
	}
	if many, ok := e.(interface{ Unwrap() []error }); ok {
		for _, child := range many.Unwrap() {
			k := bindingTreeKind(child)
			if k != BindingErrorInput {
				return k
			}
		}
	}
	if one, ok := e.(interface{ Unwrap() error }); ok {
		if child := one.Unwrap(); child != nil {
			k := bindingTreeKind(child)
			if k != BindingErrorInput {
				return k
			}
		}
	}
	return kind
}
func bindingBodyError(e error) error {
	if e == http.ErrAbortHandler {
		panic(e)
	}
	kind := bindingErrorKind(e)
	code := "conversion"
	switch kind {
	case BindingErrorConfiguration:
		code = "configuration"
	case BindingErrorCanceled:
		code = "canceled"
	case BindingErrorLimit:
		code = "limit"
	case BindingErrorUnsupportedMedia:
		code = "unsupported"
	}
	return bindingFailure(kind, code, "", e)
}

type bindingPanicFault struct{ cause error }

func (e *bindingPanicFault) Error() string { return "nancygx: binding callback panic" }
func (e *bindingPanicFault) Unwrap() error { return e.cause }
func bindingBodyInput(c *Context, t reflect.Type, opts BindingOptions, cfg BindingConfig) (*bindingInput, bool, error) {
	n := bindingNode()
	if c.Request.Body == nil || c.Request.Body == http.NoBody {
		return n, false, nil
	}
	media, params, e := mime.ParseMediaType(c.Request.Header.Get("Content-Type"))
	media = strings.ToLower(media)
	if e != nil {
		return nil, false, bindingFailure(BindingErrorUnsupportedMedia, "unsupported", "", ErrUnsupportedBinding)
	}
	ch := strings.ToLower(params["charset"])
	if ch != "" && ch != "utf8" && ch != "utf-8" {
		return nil, false, bindingFailure(BindingErrorUnsupportedMedia, "encoding", "", ErrUnsupportedBinding)
	}
	if media == "application/x-www-form-urlencoded" || media == "multipart/form-data" {
		return n, false, nil
	}
	format, limit, depth, custom, e := bindingBodySelection(c, t, media)
	if e != nil {
		return nil, false, e
	}
	if err := bindingBodySchema(t, format, map[reflect.Type]bool{}); err != nil && (format == "json" || format == "xml") {
		return nil, true, bindingFailure(BindingErrorConfiguration, "configuration", "", err)
	}
	data, e := bindingReadBody(c, format, limit)
	if e != nil {
		return nil, true, e
	}
	if (format == "json" || format == "xml") && len(bytes.TrimSpace(data)) == 0 {
		return n, true, nil
	}
	if depth < cfg.MaxDepth {
		cfg.MaxDepth = depth
	}
	if custom != nil {
		n, e = bindingCustomBody(c, t, data, media, params, opts, cfg, custom, format)
	} else if format == "json" {
		n, e = bindingJSON(c, data, t, opts, cfg)
	} else {
		n, e = bindingXML(c, data, t, opts, cfg)
	}
	if e != nil {
		e = bindingBodyError(e)
		var b *BindingError
		if opts.IgnoreErrors && errors.As(e, &b) && b != nil && b.Kind == BindingErrorInput {
			return bindingNode(), true, nil
		}
		return nil, true, e
	}
	return n, true, nil
}

// Unlike ordinary input errors, every callback panic is a fatal configuration fault.
func bindingCallback(f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			if p == http.ErrAbortHandler {
				panic(p)
			}
			cause := error(ErrInvalidBinding)
			if e, ok := p.(error); ok {
				cause = errors.Join(cause, e)
			}
			err = &bindingPanicFault{cause: cause}
		}
	}()
	err = f()
	if err == http.ErrAbortHandler {
		panic(err)
	}
	return err
}

func bindingBodySelection(c *Context, t reflect.Type, media string) (string, int64, int, *BindingExtensionOption, error) {
	format := ""
	limit := int64(0)
	depth := 0
	switch {
	case media == "application/json" || media == "text/json" || strings.HasSuffix(media, "+json"):
		format = "json"
		v := DefaultJSONConfig()
		if x, err := Config[JSONConfig](c); err == nil {
			v = x
		}
		limit = v.MaxBodyBytes
		depth = v.MaxDepth
	case media == "application/xml" || media == "text/xml" || strings.HasSuffix(media, "+xml"):
		format = "xml"
		v := DefaultXMLConfig()
		if x, err := Config[XMLConfig](c); err == nil {
			v = x
		}
		limit = v.MaxBodyBytes
		depth = v.MaxDepth
	default:
		if bindingExtension(c, "body", t, media) == nil {
			return "", 0, 0, nil, bindingFailure(BindingErrorUnsupportedMedia, "unsupported", "", ErrUnsupportedBinding)
		}
		format = media
		limit = bindingExtension(c, "body", t, media).limits.MaxBodyBytes
		depth = bindingExtension(c, "body", t, media).limits.MaxDepth
	}
	custom := bindingExtension(c, "body", t, media)
	if custom != nil {
		if custom.limits.MaxBodyBytes < limit {
			limit = custom.limits.MaxBodyBytes
		}
		if custom.limits.MaxDepth < depth {
			depth = custom.limits.MaxDepth
		}
	}
	return format, limit, depth, custom, nil
}
