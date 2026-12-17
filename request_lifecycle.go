package nancygx

import (
	"context"
	"errors"
	"net/http"
	"sync"
)

type executionKey struct{}
type requestScope struct {
	bindingMu         sync.Mutex
	uploadConfig      UploadConfig
	uploadBinding     BindingConfig
	uploadParts       int
	uploadFiles       []UploadedFile
	bindingBody       []byte
	bindingFormat     string
	bindingLimit      int64
	bindingRead       bool
	bindingReadError  error
	bindingParsed     bool
	bindingFormValues Dictionary
	bindingFormError  error
	dependencies      *Scope
	mu                sync.Mutex
	closed            bool
	cleanups          []Cleanup
	errs              []error
}

func (c *Context) DeferCleanup(f Cleanup) error {
	if f == nil {
		return ErrInvalidRegistration
	}
	if c.scope == nil {
		return ErrRequestScopeClosed
	}
	s := c.scope
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrRequestScopeClosed
	}
	s.cleanups = append(s.cleanups, f)
	return nil
}
func (c *Context) CleanupErrors() []error {
	if c.scope == nil {
		return nil
	}
	s := c.scope
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]error(nil), s.errs...)
}
func requestCallback(f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			if p == http.ErrAbortHandler {
				panic(p)
			}
			if e, ok := p.(error); ok {
				err = &callbackPanicError{e}
			} else {
				err = errors.New("nancygx: request lifecycle panic")
			}
		}
	}()
	err = f()
	if err == http.ErrAbortHandler {
		panic(err)
	}
	return
}

// teardownCallback retains native abort while allowing the caller to finish all
// remaining teardown and cleanup callbacks before propagating it.
func teardownCallback(f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			if p == http.ErrAbortHandler {
				err = http.ErrAbortHandler
			} else {
				panic(p)
			}
		}
	}()
	return requestCallback(f)
}
func (n *Nancy) finishRequest(c *Context) {
	var errs []error
	abort := false
	for i := len(n.requestTeardown) - 1; i >= 0; i-- {
		h := n.requestTeardown[i].hook
		err := teardownCallback(func() error { return h(c) })
		if err == http.ErrAbortHandler {
			abort = true
		} else {
			errs = append(errs, err)
		}
	}
	s := c.scope
	s.mu.Lock()
	s.closed = true
	stack := s.cleanups
	s.mu.Unlock()
	for i := len(stack) - 1; i >= 0; i-- {
		f := stack[i]
		err := teardownCallback(func() error { return f(c.Request.Context()) })
		if err == http.ErrAbortHandler {
			abort = true
		} else {
			errs = append(errs, err)
		}
	}
	s.mu.Lock()
	for _, e := range errs {
		if e != nil {
			s.errs = append(s.errs, e)
		}
	}
	s.mu.Unlock()
	if abort {
		panic(http.ErrAbortHandler)
	}
}
func (n *Nancy) startRequest(c *Context) error {
	for _, h := range n.requestStartup {
		if e := requestCallback(func() error { return h.hook(c) }); e != nil {
			c.failure = errors.Join(ErrRequestStartup, e)
			c.failureStage = "request-startup"
			return c.failure
		}
	}
	return nil
}
func candidateContext(base *Context, c *Context) *Context {
	if base == nil {
		return c
	}
	c.Request = base.Request
	c.scope = base.scope
	c.rawURI = base.rawURI
	c.rawQuery = base.rawQuery
	for k, v := range base.Items {
		c.Items[k] = v
	}
	return c
}
func withExecution(r *http.Request, c *Context) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), executionKey{}, c))
}

// callbackPanicError retains an error cause without publishing panic text.
type callbackPanicError struct{ cause error }

func (e *callbackPanicError) Error() string { return "nancygx: request callback panic" }
func (e *callbackPanicError) Unwrap() error { return e.cause }
