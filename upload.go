package nancygx

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"os"
	"sync"
)

var ErrUploadClosed = errors.New("nancygx: upload closed")

// UploadedFile is immutable metadata and a request-scoped resource. Copy data before the request ends.
type UploadedFile struct {
	field, filename, contentType string
	size                         int64
	data                         []byte
	path                         string
	owner                        *uploadOwner
	host                         *multipart.FileHeader
}

func (f UploadedFile) FieldName() string   { return f.field }
func (f UploadedFile) Filename() string    { return f.filename }
func (f UploadedFile) ContentType() string { return f.contentType }
func (f UploadedFile) Size() int64         { return f.size }

type uploadOwner struct {
	mu      sync.Mutex
	c       *Context
	closed  bool
	paths   []string
	readers map[*uploadReader]bool
}
type uploadReader struct {
	owner  *uploadOwner
	reader io.Reader
	closer io.Closer
	closed bool
}

func (f UploadedFile) Open() (io.ReadCloser, error) {
	o := f.owner
	if o == nil {
		return nil, ErrUploadClosed
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return nil, ErrUploadClosed
	}
	if e := bindingActive(o.c); e != nil {
		return nil, errors.Join(ErrUploadClosed, e)
	}
	r := &uploadReader{owner: o, reader: bytes.NewReader(f.data)}
	if f.host != nil {
		h, e := f.host.Open()
		if e != nil {
			return nil, e
		}
		r.reader = h
		r.closer = h
	} else if f.path != "" {
		h, e := os.Open(f.path)
		if e != nil {
			return nil, e
		}
		r.reader = h
		r.closer = h
	}
	o.readers[r] = true
	return r, nil
}
func (r *uploadReader) Read(p []byte) (int, error) {
	o := r.owner
	o.mu.Lock()
	defer o.mu.Unlock()
	if r.closed || o.closed {
		return 0, ErrUploadClosed
	}
	if e := bindingActive(o.c); e != nil {
		return 0, errors.Join(ErrUploadClosed, e)
	}
	return r.reader.Read(p)
}
func (r *uploadReader) Close() error {
	o := r.owner
	o.mu.Lock()
	defer o.mu.Unlock()
	return r.close()
}
func (r *uploadReader) close() error {
	if r.closed {
		return nil
	}
	r.closed = true
	delete(r.owner.readers, r)
	if r.closer != nil {
		return r.closer.Close()
	}
	return nil
}
func (o *uploadOwner) cleanup(context.Context) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed {
		return nil
	}
	o.closed = true
	var errs []error
	for r := range o.readers {
		errs = append(errs, r.close())
	}
	for _, p := range o.paths {
		errs = append(errs, os.Remove(p))
	}
	return errors.Join(errs...)
}
func (o *uploadOwner) fail() {
	if e := o.cleanup(context.Background()); e != nil {
		o.c.scope.mu.Lock()
		o.c.scope.errs = append(o.c.scope.errs, e)
		o.c.scope.mu.Unlock()
	}
}

// Uploads parses multipart input once and returns files in wire order.
func Uploads(c *Context) ([]UploadedFile, error) {
	if e := bindingActive(c); e != nil {
		return nil, e
	}
	_, files, e := uploadParse(c)
	return append([]UploadedFile(nil), files...), e
}
