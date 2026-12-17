package nancygx

import (
	"mime/multipart"
	"net/textproto"
	"net/url"
	"unicode/utf8"
)

// Host parsing consumes wire bytes before Nancy; these bounds cover decoded data only.
func bindingHostForm(values url.Values, cfg BindingConfig, limit int) (Dictionary, error) {
	d := Dictionary{}
	var bytes int64
	count := 0
	for key, vs := range values {
		bytes += int64(len(key))
		if !utf8.ValidString(key) {
			return nil, bindingBodyError(ErrInvalidBinding)
		}
		for _, v := range vs {
			bytes += int64(len(v))
			count++
			if !utf8.ValidString(v) {
				return nil, bindingBodyError(ErrInvalidBinding)
			}
		}
		d[key] = append([]string(nil), vs...)
	}
	if bytes > cfg.MaxFormBytes || count > limit || count > cfg.MaxFields || count > cfg.MaxCollectionElements {
		return nil, bindingBodyError(ErrBindingLimit)
	}
	return d, nil
}
func uploadHost(c *Context, o *uploadOwner, cfg UploadConfig, bc BindingConfig, parts int) (Dictionary, []UploadedFile, error) {
	host := c.Request.MultipartForm
	values, e := bindingHostForm(host.Value, bc, parts)
	if e != nil {
		return nil, nil, e
	}
	count := 0
	var total int64
	for k, v := range host.Value {
		for _, s := range v {
			count++
			total += int64(len(k) + len(s))
		}
	}
	files := []UploadedFile{}
	for _, key := range sortedJSONKeysHost(host.File) {
		if !utf8.ValidString(key) {
			return nil, nil, bindingBodyError(ErrInvalidBinding)
		}
		if _, ok := values[key]; ok {
			return nil, nil, bindingBodyError(ErrInvalidBinding)
		}
		for _, fh := range host.File[key] {
			if fh == nil || fh.Size < 0 {
				return nil, nil, bindingBodyError(ErrInvalidBinding)
			}
			count++
			total += fh.Size
			if count > parts || count > bc.MaxFields || count > bc.MaxCollectionElements || fh.Size > cfg.MaxFileBytes || total > cfg.MaxBodyBytes {
				return nil, nil, bindingBodyError(ErrBindingLimit)
			}
			copy := *fh
			copy.Header = make(textproto.MIMEHeader, len(fh.Header))
			for k, v := range fh.Header {
				copy.Header[k] = append([]string(nil), v...)
			}
			files = append(files, UploadedFile{field: key, filename: fh.Filename, contentType: fh.Header.Get("Content-Type"), size: fh.Size, host: &copy, owner: o})
		}
	}
	return values, files, nil
}
func sortedJSONKeysHost(m map[string][]*multipart.FileHeader) []string {
	d := map[string]any{}
	for k := range m {
		d[k] = nil
	}
	return sortedJSONKeys(d)
}

func bindingHostFormInput(c *Context, cfg BindingConfig, limit int) (Dictionary, error) {
	s := c.scope
	s.bindingMu.Lock()
	defer s.bindingMu.Unlock()
	if s.bindingRead && (s.bindingFormat != "host:form" || s.bindingLimit != cfg.MaxFormBytes) {
		return nil, bindingFailure(BindingErrorConfiguration, "configuration", "", ErrInvalidBinding)
	}
	if !s.bindingRead {
		s.bindingRead = true
		s.bindingFormat = "host:form"
		s.bindingLimit = cfg.MaxFormBytes
		s.bindingParsed = true
		s.bindingFormValues, s.bindingFormError = bindingHostForm(c.Request.PostForm, cfg, limit)
	}
	return s.bindingFormValues, s.bindingFormError
}
