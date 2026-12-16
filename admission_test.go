package nancygx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func admissionApp(t *testing.T, policy AdmissionConfig, n *Nancy) *Application {
	t.Helper()
	n, err := n.Configure(WithConfig(policy))
	if err != nil {
		t.Fatal(err)
	}
	a, err := n.Build(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a
}
func waitQueued(a *Application) {
	for {
		a.mu.Lock()
		q, changed := a.queued, a.changed
		a.mu.Unlock()
		if q > 0 {
			return
		}
		<-changed
	}
}
func TestAdmissionBoundsCancellationShutdown(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	a := admissionApp(t, AdmissionConfig{MaxConcurrent: 1, MaxQueued: 1}, New("/").Get("/", func() string { close(entered); <-release; return "running" }))
	first := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { defer close(done); a.ServeHTTP(first, httptest.NewRequest("GET", "/", nil)) }()
	<-entered
	ctx, cancel := context.WithCancel(context.Background())
	queued := httptest.NewRecorder()
	qdone := make(chan struct{})
	go func() { defer close(qdone); a.ServeHTTP(queued, httptest.NewRequest("GET", "/", nil).WithContext(ctx)) }()
	waitQueued(a)
	third := httptest.NewRecorder()
	a.ServeHTTP(third, httptest.NewRequest("GET", "/", nil))
	if third.Code != 503 {
		t.Error(third.Code)
	}
	cancel()
	<-qdone
	if queued.Code != 408 {
		t.Error(queued.Code)
	}
	queued = httptest.NewRecorder()
	qdone = make(chan struct{})
	go func() { defer close(qdone); a.ServeHTTP(queued, httptest.NewRequest("GET", "/", nil)) }()
	waitQueued(a)
	shutdown := make(chan error, 1)
	go func() { shutdown <- a.Shutdown(context.Background()) }()
	<-qdone
	if queued.Code != 503 {
		t.Error(queued.Code)
	}
	select {
	case <-shutdown:
		t.Error("shutdown left running request")
	default:
	}
	close(release)
	<-done
	if err := <-shutdown; err != nil {
		t.Error(err)
	}
	if first.Body.String() != "running" {
		t.Error(first.Body.String())
	}
}
func TestAdmissionDeadlineAndIntentionalResponse(t *testing.T) {
	for _, intentional := range []bool{false, true} {
		a := admissionApp(t, AdmissionConfig{RequestTimeout: time.Millisecond}, New("/").Get("/", func(c *Context) (Response, error) {
			<-c.Request.Context().Done()
			if intentional {
				return Text("kept"), nil
			}
			return Response{}, errors.Join(errors.New("wrapped"), c.Request.Context().Err())
		}))
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		want := 504
		if intentional {
			want = 200
		}
		if w.Code != want {
			t.Fatalf("intentional %v: %d %s", intentional, w.Code, w.Body.String())
		}
	}
}
func TestAdmissionQueueTimeout(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	a := admissionApp(t, AdmissionConfig{MaxConcurrent: 1, MaxQueued: 1, QueueTimeout: time.Millisecond}, New("/").Get("/", func() string { close(entered); <-release; return "ok" }))
	done := make(chan struct{})
	go func() { defer close(done); a.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil)) }()
	<-entered
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	close(release)
	<-done
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
}
func TestAdmissionConfiguration(t *testing.T) {
	for _, p := range []AdmissionConfig{{MaxConcurrent: -1}, {MaxConcurrent: 1000001}, {MaxQueued: -1}, {MaxConcurrent: 1, MaxQueued: 1000001}, {QueueTimeout: -1}, {RequestTimeout: -1}, {MaxQueued: 1}, {QueueTimeout: 1}} {
		if _, err := New("/").Configure(WithConfig(p)); !errors.Is(err, ErrInvalidConfiguration) {
			t.Errorf("%+v: %v", p, err)
		}
	}
	n, err := New("/").Get("/", func() string { t.Error("unbuilt callback"); return "" }).Configure(WithConfig(AdmissionConfig{RequestTimeout: time.Second}))
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	n.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
}

func TestAdmissionPendingStartupReadiness(t *testing.T) {
	for _, fail := range []bool{false, true} {
		published := make(chan *Application, 1)
		release := make(chan struct{})
		cause := errors.New("startup")
		n := New("/").WithStartup("pending", func(ctx context.Context, a *Application) error {
			published <- a
			<-release
			if fail {
				return cause
			}
			return nil
		})
		type result struct {
			a   *Application
			err error
		}
		done := make(chan result, 1)
		go func() { a, err := n.Build(context.Background()); done <- result{a, err} }()
		a := <-published
		if a.Ready() {
			t.Error("premature readiness")
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		if w.Code != 503 {
			t.Error(w.Code)
		}
		close(release)
		r := <-done
		if fail {
			if !errors.Is(r.err, cause) || a.Ready() {
				t.Fatal(r.err)
			}
		} else {
			if r.err != nil || !a.Ready() {
				t.Fatal(r.err)
			}
			a.Close()
		}
	}
}
func TestAdmissionBudgetHookCleanup(t *testing.T) {
	var cleaned bool
	n := New("/").WithRequestStartup("deadline", func(c *Context) error {
		c.DeferCleanup(func(ctx context.Context) error { cleaned = ctx.Err() == context.DeadlineExceeded; return nil })
		<-c.Request.Context().Done()
		return c.Request.Context().Err()
	}).Get("/", func() string { t.Error("route after failed hook"); return "" })
	a := admissionApp(t, AdmissionConfig{MaxConcurrent: 1, RequestTimeout: time.Millisecond}, n)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 504 || !cleaned {
		t.Fatal(w.Code, cleaned)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active != 0 || a.running != 0 {
		t.Fatal("permit leak")
	}
}
func TestAdmissionPermitsErrorAbortCancel(t *testing.T) {
	for _, mode := range []string{"error", "abort", "cancel"} {
		n := New("/").Get("/", func(c *Context) (string, error) {
			switch mode {
			case "abort":
				panic(http.ErrAbortHandler)
			case "cancel":
				return "", context.Canceled
			}
			return "", errors.New("failure")
		})
		a := admissionApp(t, AdmissionConfig{MaxConcurrent: 1}, n)
		func() {
			defer func() {
				if v := recover(); v != nil && v != http.ErrAbortHandler {
					panic(v)
				}
			}()
			a.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
		}()
		a.mu.Lock()
		running, active := a.running, a.active
		a.mu.Unlock()
		if running != 0 || active != 0 {
			t.Fatal(mode, running, active)
		}
	}
}

func TestAdmissionStartupDeadlineRollback(t *testing.T) {
	published := make(chan *Application, 1)
	cleaned := make(chan struct{})
	n := New("/").WithStartup("pending", func(ctx context.Context, a *Application) error {
		a.DeferCleanup(func(context.Context) error { close(cleaned); return nil })
		published <- a
		<-ctx.Done()
		return ctx.Err()
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := n.Build(ctx); done <- err }()
	a := <-published
	if err := <-done; !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	<-cleaned
	if a.Ready() {
		t.Fatal("ready after failure")
	}
}
func TestAdmissionShutdownDeadlineRetry(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	cleaned := false
	n := New("/").WithStartup("owner", func(_ context.Context, a *Application) error {
		return a.DeferCleanup(func(context.Context) error { cleaned = true; return nil })
	}).Get("/", func(c *Context) string { close(entered); <-c.Request.Context().Done(); <-release; return "done" })
	a := admissionApp(t, AdmissionConfig{MaxConcurrent: 1}, n)
	done := make(chan struct{})
	go func() { defer close(done); a.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil)) }()
	<-entered
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	if err := a.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if cleaned {
		t.Fatal("resource closed during use")
	}
	close(release)
	<-done
	if err := a.Shutdown(context.Background()); err != nil || !cleaned {
		t.Fatal(err, cleaned)
	}
}
func TestAdmissionUnrelatedErrorAndCustomOnError(t *testing.T) {
	for _, custom := range []bool{false, true} {
		n := New("/").Get("/", func(c *Context) (string, error) { <-c.Request.Context().Done(); return "", errors.New("unrelated") })
		if custom {
			n = n.WithApplicationPipelines(Pipelines{OnError: Pipeline[ErrorHandler]{}.Add("custom", func(*Context, *ExecutionError) (*Response, error) {
				r := Text("custom").WithStatus(418)
				return &r, nil
			})})
		}
		a := admissionApp(t, AdmissionConfig{RequestTimeout: time.Millisecond}, n)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		want := 500
		if custom {
			want = 418
		}
		if w.Code != want {
			t.Fatal(w.Code)
		}
	}
}

func TestAdmissionQueueBudgetAndSuccess(t *testing.T) {
	for _, deadline := range []bool{false, true} {
		entered, release := make(chan struct{}), make(chan struct{})
		calls := 0
		a := admissionApp(t, AdmissionConfig{MaxConcurrent: 1, MaxQueued: 1}, New("/").Get("/", func() string {
			calls++
			if calls == 1 {
				close(entered)
				<-release
			}
			return "ok"
		}))
		done := make(chan struct{})
		go func() { defer close(done); a.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil)) }()
		<-entered
		ctx := context.Background()
		cancel := func() {}
		if deadline {
			ctx, cancel = context.WithTimeout(ctx, time.Second)
		}
		w := httptest.NewRecorder()
		queued := make(chan struct{})
		go func() { defer close(queued); a.ServeHTTP(w, httptest.NewRequest("GET", "/", nil).WithContext(ctx)) }()
		waitQueued(a)
		if deadline {
			<-queued
			if w.Code != 504 {
				t.Error(w.Code)
			}
			close(release)
		} else {
			close(release)
			<-queued
			if w.Code != 200 || w.Body.String() != "ok" {
				t.Error(w.Code, w.Body.String())
			}
		}
		cancel()
		<-done
	}
}
func TestAdmissionPipelineBudget(t *testing.T) {
	for _, global := range []bool{false, true} {
		p := Pipelines{Before: Pipeline[BeforeHandler]{}.Add("wait", func(c *Context) (*Response, error) {
			<-c.Request.Context().Done()
			return nil, c.Request.Context().Err()
		})}
		n := New("/").Get("/", func() string { t.Error("route ran"); return "" })
		if global {
			n = n.WithApplicationPipelines(p)
		} else {
			n = n.WithModulePipelines(p)
		}
		a := admissionApp(t, AdmissionConfig{RequestTimeout: time.Millisecond}, n)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		if w.Code != 504 {
			t.Fatal(w.Code)
		}
	}
}
func TestAdmissionConcurrentCancellationIsolation(t *testing.T) {
	entered := make(chan string, 2)
	release := make(chan struct{})
	cleanup := make(chan string, 2)
	n := New("/").Get("/", func(c *Context) (string, error) {
		id := c.Request.Header.Get("X-ID")
		c.Items["id"] = id
		c.DeferCleanup(func(context.Context) error { cleanup <- c.Items["id"].(string); return nil })
		entered <- id
		if id == "cancel" {
			<-c.Request.Context().Done()
			return "", c.Request.Context().Err()
		}
		<-release
		if c.Request.Context().Err() != nil {
			t.Error("other canceled")
		}
		return id, nil
	})
	a := admissionApp(t, AdmissionConfig{MaxConcurrent: 2}, n)
	ctx, cancel := context.WithCancel(context.Background())
	first, second := httptest.NewRecorder(), httptest.NewRecorder()
	done := make(chan struct{}, 2)
	for _, id := range []string{"cancel", "keep"} {
		go func(id string) {
			defer func() { done <- struct{}{} }()
			r := httptest.NewRequest("GET", "/", nil)
			r.Header.Set("X-ID", id)
			w := second
			if id == "cancel" {
				r = r.WithContext(ctx)
				w = first
			}
			a.ServeHTTP(w, r)
		}(id)
	}
	<-entered
	<-entered
	cancel()
	if id := <-cleanup; id != "cancel" {
		t.Fatal(id)
	}
	close(release)
	<-done
	<-done
	if id := <-cleanup; id != "keep" {
		t.Fatal(id)
	}
	if first.Code != 408 || second.Code != 200 || second.Body.String() != "keep" {
		t.Fatal(first.Code, second.Code, second.Body.String())
	}
}

func TestAdmissionDevelopmentTraceKeepsDeadlineStatus(t *testing.T) {
	n, err := New("/").Configure(WithConfig(TracingConfig{Enabled: true, DisplayErrorTraces: true}))
	if err != nil {
		t.Fatal(err)
	}
	n = n.Get("/", func(c *Context) (string, error) { <-c.Request.Context().Done(); return "", c.Request.Context().Err() })
	a := admissionApp(t, AdmissionConfig{RequestTimeout: time.Millisecond}, n)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 504 || w.Body.Len() == 0 {
		t.Fatal(w.Code, w.Body.String())
	}
}
