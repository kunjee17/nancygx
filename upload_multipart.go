package nancygx

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"strings"
	"unicode/utf8"
)

type uploadCounter struct {
	r    io.Reader
	left int64
}

func (r *uploadCounter) Read(p []byte) (int, error) {
	if r.left < 0 {
		return 0, ErrBindingLimit
	}
	if int64(len(p)) > r.left+1 {
		p = p[:r.left+1]
	}
	n, e := r.r.Read(p)
	r.left -= int64(n)
	if r.left < 0 {
		return n, ErrBindingLimit
	}
	return n, e
}
func uploadParse(c *Context) (Dictionary, []UploadedFile, error) {
	if c.Request.MultipartForm == nil && (c.Request.Body == nil || c.Request.Body == http.NoBody) {
		return nil, nil, nil
	}
	media, params, e := mime.ParseMediaType(c.Request.Header.Get("Content-Type"))
	if e != nil || media != "multipart/form-data" {
		return nil, nil, bindingFailure(BindingErrorUnsupportedMedia, "unsupported", "", ErrUnsupportedBinding)
	}
	boundary := params["boundary"]
	w := multipart.NewWriter(io.Discard)
	if boundary == "" || w.SetBoundary(boundary) != nil {
		return nil, nil, bindingFailure(BindingErrorInput, "encoding", "", ErrInvalidBinding)
	}
	if ch := strings.ToLower(params["charset"]); ch != "" && ch != "utf8" && ch != "utf-8" {
		return nil, nil, bindingFailure(BindingErrorUnsupportedMedia, "encoding", "", ErrUnsupportedBinding)
	}
	cfg := DefaultUploadConfig()
	if v, e := Config[UploadConfig](c); e == nil {
		cfg = v
	}
	bc := DefaultBindingConfig()
	if v, e := Config[BindingConfig](c); e == nil {
		bc = v
	}
	parts := DefaultRequestConfig().ParameterLimit
	if v, e := Config[RequestConfig](c); e == nil {
		parts = v.ParameterLimit
	}
	if cfg.MaxParts < parts {
		parts = cfg.MaxParts
	}
	s := c.scope
	s.bindingMu.Lock()
	defer s.bindingMu.Unlock()
	if s.bindingRead && (s.bindingFormat != "multipart:"+boundary || s.uploadConfig != cfg || s.uploadBinding != bc || s.uploadParts != parts) {
		return nil, nil, bindingFailure(BindingErrorConfiguration, "configuration", "", ErrInvalidBinding)
	}
	if !s.bindingRead {
		s.bindingRead = true
		s.bindingFormat = "multipart:" + boundary
		s.bindingLimit = cfg.MaxBodyBytes
		s.uploadConfig = cfg
		s.uploadBinding = bc
		s.uploadParts = parts
		o := &uploadOwner{c: c, readers: map[*uploadReader]bool{}}
		success := false
		defer func() {
			if !success {
				if s.bindingReadError == nil {
					s.bindingReadError = http.ErrAbortHandler
				}
				s.bindingFormValues = nil
				s.uploadFiles = nil
				o.fail()
			}
		}()
		if e = c.DeferCleanup(o.cleanup); e != nil {
			s.bindingReadError = e
		} else {
			s.bindingReadError = bindingCallback(func() error {
				o.mu.Lock()
				defer o.mu.Unlock()
				var err error
				if c.Request.MultipartForm != nil {
					s.bindingFormValues, s.uploadFiles, err = uploadHost(c, o, cfg, bc, parts)
				} else {
					s.bindingFormValues, s.uploadFiles, err = uploadStream(c, o, boundary, cfg, bc, parts)
				}
				return err
			})
		}
		success = s.bindingReadError == nil
	}
	if e := bindingActive(c); e != nil {
		return nil, nil, e
	}
	if s.bindingReadError != nil {
		return nil, nil, bindingBodyError(s.bindingReadError)
	}
	return s.bindingFormValues, s.uploadFiles, nil
}
func uploadStream(c *Context, o *uploadOwner, boundary string, cfg UploadConfig, bc BindingConfig, limit int) (Dictionary, []UploadedFile, error) {
	counter := &uploadCounter{r: bindingReader{c}, left: cfg.MaxBodyBytes}
	mr := multipart.NewReader(counter, boundary)
	values := Dictionary{}
	var files []UploadedFile
	seen := map[string]bool{}
	memory := cfg.MemoryBytes
	text := bc.MaxFormBytes
	for count := 0; ; count++ {
		p, e := mr.NextRawPart()
		if e == io.EOF {
			_, e = io.Copy(io.Discard, counter)
			return values, files, e
		}
		if e != nil {
			return nil, nil, e
		}
		if count >= limit || count >= bc.MaxFields || count >= bc.MaxCollectionElements {
			return nil, nil, ErrBindingLimit
		}
		name, filename, isFile, e := uploadMetadata(p.Header)
		if e != nil {
			return nil, nil, e
		}
		if prior, ok := seen[name]; ok && prior != isFile {
			return nil, nil, ErrInvalidBinding
		}
		seen[name] = isFile
		if isFile {
			f, e := uploadSpool(c, o, p, cfg, memory)
			if e != nil {
				return nil, nil, e
			}
			f.field = name
			f.filename = filename
			f.contentType = p.Header.Get("Content-Type")
			memory -= int64(len(f.data))
			files = append(files, f)
		} else {
			b, e := uploadText(p, text)
			if e != nil {
				return nil, nil, e
			}
			text -= int64(len(b))
			if text < 0 {
				return nil, nil, ErrBindingLimit
			}
			if !utf8.Valid(b) {
				return nil, nil, ErrInvalidBinding
			}
			vs, _ := values[name].([]string)
			values[name] = append(vs, string(b))
		}
	}
}
func uploadSpool(c *Context, o *uploadOwner, r io.Reader, cfg UploadConfig, memory int64) (f UploadedFile, err error) {
	f.owner = o
	var disk *os.File
	defer func() {
		if disk != nil {
			if e := disk.Close(); e != nil {
				err = errors.Join(err, bindingFailure(BindingErrorConfiguration, "configuration", "", e))
			}
		}
	}()
	buf := make([]byte, 32768)
	for {
		if e := bindingActive(c); e != nil {
			return f, e
		}
		n, e := r.Read(buf)
		if n > 0 {
			f.size += int64(n)
			if f.size > cfg.MaxFileBytes {
				return f, ErrBindingLimit
			}
			if disk == nil && f.size > memory {
				disk, err = os.CreateTemp(cfg.TempDir, "nancygx-upload-*")
				if err != nil {
					return f, bindingFailure(BindingErrorConfiguration, "configuration", "", err)
				}
				f.path = disk.Name()
				o.paths = append(o.paths, f.path)
				if _, err = disk.Write(f.data); err != nil {
					return f, bindingFailure(BindingErrorConfiguration, "configuration", "", err)
				}
				f.data = nil
			}
			if disk != nil {
				if _, err = disk.Write(buf[:n]); err != nil {
					return f, bindingFailure(BindingErrorConfiguration, "configuration", "", err)
				}
			} else {
				f.data = append(f.data, buf[:n]...)
			}
		}
		if e == io.EOF {
			return f, nil
		}
		if e != nil {
			return f, e
		}
	}
}

func uploadMetadata(h textproto.MIMEHeader) (name, filename string, file bool, err error) {
	if len(h.Values("Content-Disposition")) != 1 || len(h.Values("Content-Transfer-Encoding")) > 1 || len(h.Values("Content-Type")) > 1 {
		return "", "", false, ErrInvalidBinding
	}
	raw := h.Get("Content-Disposition")
	if !uploadExtendedValid(raw) {
		return "", "", false, ErrInvalidBinding
	}
	typ, p, e := mime.ParseMediaType(raw)
	name = p["name"]
	filename, file = p["filename"]
	if e != nil || typ != "form-data" || name == "" || !utf8.ValidString(name) || !utf8.ValidString(filename) {
		return "", "", false, ErrInvalidBinding
	}
	switch strings.ToLower(h.Get("Content-Transfer-Encoding")) {
	case "", "binary", "7bit", "8bit":
	default:
		return "", "", false, ErrInvalidBinding
	}
	return
}
func uploadText(p *multipart.Part, limit int64) ([]byte, error) {
	if ct := p.Header.Get("Content-Type"); ct != "" {
		_, pr, e := mime.ParseMediaType(ct)
		ch := strings.ToLower(pr["charset"])
		if e != nil || (ch != "" && ch != "utf8" && ch != "utf-8") {
			return nil, ErrInvalidBinding
		}
	}
	return io.ReadAll(io.LimitReader(p, limit+1))
}

// Validate extended metadata independently: ParseMediaType otherwise silently drops
// unsupported charsets or malformed percent escapes and may fall back to filename.
func uploadExtendedValid(raw string) bool {
	start := 0
	quoted, escaped := false, false
	for i := 0; i <= len(raw); i++ {
		if i < len(raw) {
			ch := raw[i]
			if escaped {
				escaped = false
				continue
			}
			if quoted && ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				quoted = !quoted
			}
			if quoted || ch != ';' {
				continue
			}
		}
		segment := strings.TrimSpace(raw[start:i])
		start = i + 1
		eq := strings.IndexByte(segment, '=')
		if eq < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(segment[:eq]))
		// Numbered RFC2231 continuations are outside the supported metadata
		// boundary, including syntactically valid continuations. Reject before
		// ParseMediaType can silently drop a failed continuation decode.
		base, suffix, extended := strings.Cut(key, "*")
		if extended && (base == "filename" || base == "name") && len(suffix) > 0 && suffix[0] >= '0' && suffix[0] <= '9' {
			return false
		}
		if key != "filename*" && key != "name*" {
			continue
		}
		_, params, e := mime.ParseMediaType("form-data; " + segment)
		value, ok := params[strings.TrimSuffix(key, "*")]
		if e != nil || !ok || !utf8.ValidString(value) {
			return false
		}
	}
	return true
}
