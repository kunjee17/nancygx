package nancygx

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"sync"
)

type Cleanup func(context.Context) error
type StartupHook func(context.Context, *Application) error
type RequestStartupHook func(*Context) error
type RequestTeardownHook func(*Context) error

var ErrApplicationNotReady = errors.New("nancygx: application not ready")
var ErrApplicationClosed = errors.New("nancygx: application closed")
var ErrRequestScopeClosed = errors.New("nancygx: request scope closed")
var ErrApplicationStartup = errors.New("nancygx: application startup failed")
var ErrRequestStartup = errors.New("nancygx: request startup failed")

type namedHook[T any] struct {
	name string
	hook T
}

func registerHook[T any](old []namedHook[T], name string, hook T, replace bool) []namedHook[T] {
	if !validID(name) || len(name) > 256 || reflect.ValueOf(hook).IsNil() {
		panic(ErrInvalidRegistration)
	}
	out := append([]namedHook[T](nil), old...)
	for i, h := range out {
		if h.name == name {
			if !replace {
				panic(ErrInvalidRegistration)
			}
			out[i].hook = hook
			return out
		}
	}
	if replace {
		panic(ErrInvalidRegistration)
	}
	return append(out, namedHook[T]{name, hook})
}
func (n *Nancy) WithStartup(name string, h StartupHook) *Nancy {
	s := n.Clone()
	s.startup = registerHook(n.startup, name, h, false)
	return s
}
func (n *Nancy) ReplaceStartup(name string, h StartupHook) *Nancy {
	s := n.Clone()
	s.startup = registerHook(n.startup, name, h, true)
	return s
}
func (n *Nancy) WithRequestStartup(name string, h RequestStartupHook) *Nancy {
	s := n.Clone()
	s.requestStartup = registerHook(n.requestStartup, name, h, false)
	return s
}
func (n *Nancy) ReplaceRequestStartup(name string, h RequestStartupHook) *Nancy {
	s := n.Clone()
	s.requestStartup = registerHook(n.requestStartup, name, h, true)
	return s
}
func (n *Nancy) WithRequestTeardown(name string, h RequestTeardownHook) *Nancy {
	s := n.Clone()
	s.requestTeardown = registerHook(n.requestTeardown, name, h, false)
	return s
}
func (n *Nancy) ReplaceRequestTeardown(name string, h RequestTeardownHook) *Nancy {
	s := n.Clone()
	s.requestTeardown = registerHook(n.requestTeardown, name, h, true)
	return s
}
func safeLifecycle(f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			if e, ok := p.(error); ok {
				err = fmt.Errorf("nancygx: lifecycle callback panic: %w", e)
			} else {
				err = fmt.Errorf("nancygx: lifecycle callback panic")
			}
		}
	}()
	return f()
}
func runCleanups(ctx context.Context, cleanups []Cleanup) error {
	var all []error
	for i := len(cleanups) - 1; i >= 0; i-- {
		f := cleanups[i]
		all = append(all, safeLifecycle(func() error { return f(ctx) }))
	}
	return errors.Join(all...)
}

type Application struct {
	dependencyScope                   *Scope
	n                                 *Nancy
	ctx                               context.Context
	cancel                            context.CancelFunc
	mu                                sync.Mutex
	ready, stopping, closed, cleaning bool
	active                            int
	running, queued                   int
	admission                         AdmissionConfig
	changed                           chan struct{}
	cleanups                          []Cleanup
	err                               error
}

func (n *Nancy) Build(ctx context.Context) (*Application, error) {
	if ctx == nil {
		return nil, ErrInvalidRegistration
	}
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	runtime, cancel := context.WithCancel(context.WithoutCancel(ctx))
	policy, err := Config[AdmissionConfig](n)
	if err != nil {
		cancel()
		return nil, err
	}
	a := &Application{admission: policy, n: n, ctx: runtime, cancel: cancel, changed: make(chan struct{}), active: 1}
	startup, startupCancel := context.WithCancel(ctx)
	stop := context.AfterFunc(runtime, startupCancel)
	// Retained constructor contexts live until application cleanup. Put the
	// cancellation link first so resource cleanup still runs in reverse order.
	a.cleanups = append(a.cleanups, func(context.Context) error {
		stop()
		startupCancel()
		return nil
	})
	err = a.start(startup, n)
	a.mu.Lock()
	if a.stopping {
		err = errors.Join(err, ErrApplicationClosed)
	}
	a.ready = err == nil
	a.active--
	a.signal()
	a.mu.Unlock()
	if err != nil {
		stop()
		startupCancel()
		return nil, errors.Join(ErrApplicationStartup, err, a.Close())
	}
	return a, nil
}

// start runs synchronously while Build owns one drain activity. Release that
// ownership before rollback so Close can wait for all other owned work.
func (a *Application) start(ctx context.Context, n *Nancy) error {
	if err := a.prewarm(ctx); err != nil {
		return err
	}
	if err := safeLifecycle(func() error { a.n = n.buildMiddleware(); return nil }); err != nil {
		return err
	}
	for _, h := range n.startup {
		if err := a.startupError(ctx); err != nil {
			return err
		}
		if err := safeLifecycle(func() error { return h.hook(ctx, a) }); err != nil {
			return err
		}
	}
	return a.startupError(ctx)
}
func (a *Application) startupError(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stopping {
		return ErrApplicationClosed
	}
	return context.Cause(ctx)
}

func (a *Application) ConfigurationValue(t reflect.Type) Value { return a.n.ConfigurationValue(t) }
func (a *Application) Context() context.Context                { return a.ctx }
func (a *Application) Ready() bool                             { a.mu.Lock(); defer a.mu.Unlock(); return a.ready && !a.stopping }
func (a *Application) DeferCleanup(f Cleanup) error {
	if f == nil {
		return ErrInvalidRegistration
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stopping {
		return ErrApplicationClosed
	}
	a.cleanups = append(a.cleanups, f)
	return nil
}
func (a *Application) signal() { close(a.changed); a.changed = make(chan struct{}) }
func (a *Application) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := requestBudget(r.Context(), a.admission.RequestTimeout)
	defer cancel()
	status := a.admit(ctx)
	if status != 0 {
		writeResponse(w, r.Method, Status(status))
		return
	}
	defer a.releaseAdmission()
	stop := context.AfterFunc(a.ctx, cancel)
	defer stop()
	a.n.serveRouting(w, r.WithContext(context.WithValue(ctx, applicationKey{}, a)))
}
func (a *Application) Shutdown(ctx context.Context) error {
	if ctx == nil {
		return ErrInvalidRegistration
	}
	a.mu.Lock()
	a.stopping = true
	a.ready = false
	a.signal()
	for !a.closed {
		if a.active == 0 && !a.cleaning {
			a.cleaning = true
			stack := a.cleanups
			a.mu.Unlock()
			err := runCleanups(ctx, stack)
			a.cancel()
			a.mu.Lock()
			a.err = err
			a.closed = true
			a.signal()
			break
		}
		changed := a.changed
		a.mu.Unlock()
		select {
		case <-ctx.Done():
			a.cancel()
			return context.Cause(ctx)
		case <-changed:
		}
		a.mu.Lock()
	}
	err := a.err
	a.mu.Unlock()
	return err
}
func (a *Application) Close() error { a.cancel(); return a.Shutdown(context.Background()) }
