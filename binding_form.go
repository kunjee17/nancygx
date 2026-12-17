package nancygx

import (
	"mime"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

func bindingActive(c *Context) error {
	if c == nil || c.Request == nil || c.scope == nil {
		return bindingFailure(BindingErrorConfiguration, "configuration", "", ErrRequestScopeClosed)
	}
	if e := c.Request.Context().Err(); e != nil {
		return bindingFailure(BindingErrorCanceled, "canceled", "", e)
	}
	c.scope.mu.Lock()
	closed := c.scope.closed
	c.scope.mu.Unlock()
	if closed {
		return bindingFailure(BindingErrorConfiguration, "configuration", "", ErrRequestScopeClosed)
	}
	return nil
}
func bindingParse(raw string, limit int) (Dictionary, error) {
	if queryPairLimitExceeded(raw, limit) {
		return nil, bindingFailure(BindingErrorLimit, "limit", "", ErrBindingLimit)
	}
	v, e := url.ParseQuery(raw)
	if e != nil {
		return nil, bindingFailure(BindingErrorInput, "encoding", "", ErrInvalidBinding)
	}
	d := Dictionary{}
	for k, vs := range v {
		if !utf8.ValidString(k) {
			return nil, bindingFailure(BindingErrorInput, "encoding", "", ErrInvalidBinding)
		}
		for _, s := range vs {
			if !utf8.ValidString(s) {
				return nil, bindingFailure(BindingErrorInput, "encoding", "", ErrInvalidBinding)
			}
		}
		d[k] = vs
	}
	return d, nil
}
func bindingForm(c *Context, cfg BindingConfig, limit int) (Dictionary, error) {
	if c.Request.PostForm == nil && c.Request.MultipartForm == nil && (c.Request.Body == nil || c.Request.Body == http.NoBody) {
		return nil, nil
	}
	media, params, e := mime.ParseMediaType(c.Request.Header.Get("Content-Type"))
	if e == nil && media == "multipart/form-data" {
		values, files, err := uploadParse(c)
		if err != nil {
			return nil, err
		}
		d := Dictionary{}
		for k, v := range values {
			d[k] = v
		}
		for _, f := range files {
			vs, _ := d[f.field].([]UploadedFile)
			d[f.field] = append(vs, f)
		}
		return d, nil
	}
	if e != nil || media != "application/x-www-form-urlencoded" {
		return nil, bindingFailure(BindingErrorUnsupportedMedia, "unsupported", "", ErrUnsupportedBinding)
	}
	if ch := strings.ToLower(params["charset"]); ch != "" && ch != "utf-8" && ch != "utf8" {
		return nil, bindingFailure(BindingErrorUnsupportedMedia, "encoding", "", ErrUnsupportedBinding)
	}
	if c.Request.PostForm != nil {
		return bindingHostFormInput(c, cfg, limit)
	}
	data, e := bindingReadBody(c, "form", cfg.MaxFormBytes)
	if e != nil {
		return nil, e
	}
	s := c.scope
	s.bindingMu.Lock()
	defer s.bindingMu.Unlock()
	_ = data
	if !s.bindingParsed {
		s.bindingParsed = true
		s.bindingFormValues, s.bindingFormError = bindingParse(string(s.bindingBody), limit)
	}
	return s.bindingFormValues, s.bindingFormError
}

// Cooperatively observe cancellation between host reads without detached workers.
type bindingReader struct{ c *Context }

func (r bindingReader) Read(p []byte) (int, error) {
	if e := r.c.Request.Context().Err(); e != nil {
		return 0, e
	}
	return r.c.Request.Body.Read(p)
}
