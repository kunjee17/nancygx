package nancygx

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

type pipelineErrorEnvelope struct{ cause error }

func (e *pipelineErrorEnvelope) Error() string { return "envelope: " + e.cause.Error() }
func (e *pipelineErrorEnvelope) Unwrap() error { return e.cause }

func TestExecutionErrorPreservesJoinedWrappedTree(t *testing.T) {
	other := errors.New("other branch")
	cause := errors.New("binding cause")
	typed := &ExecutionError{StageBinding, cause}
	envelope := &pipelineErrorEnvelope{typed}
	original := errors.Join(other, envelope)
	var retained *Context
	app := New("/").WithApplicationPipelines(Pipelines{OnError: Pipeline[ErrorHandler]{}.Add("check", func(c *Context, e *ExecutionError) (*Response, error) {
		retained = c
		assertExecutionTree(t, e, other, cause, envelope)
		r := Text("handled")
		return &r, nil
	})}).Get("/", func() (string, error) { return "", original })
	if w := dispatchPipeline(app, "GET", "/"); w.Body.String() != "handled" {
		t.Fatal(w.Body.String())
	}
	assertExecutionTree(t, retained.ExecutionError(), other, cause, envelope)
}
func assertExecutionTree(t *testing.T, e *ExecutionError, other, cause error, envelope *pipelineErrorEnvelope) {
	t.Helper()
	if e == nil || e.Stage != StageBinding {
		t.Fatalf("stage lost: %#v", e)
	}
	if !errors.Is(e, other) || !errors.Is(e, cause) {
		t.Errorf("joined error branches lost: %v", e)
	}
	var found *pipelineErrorEnvelope
	if !errors.As(e, &found) || found != envelope {
		t.Errorf("custom envelope lost: %v", e)
	}
}
func TestExecutionErrorTypedPanicRedaction(t *testing.T) {
	for _, wrapped := range []bool{false, true} {
		t.Run(fmt.Sprint(wrapped), func(t *testing.T) {
			cause := errors.New("panic-secret")
			var panicError error = &ExecutionError{StageRendering, cause}
			if wrapped {
				panicError = &pipelineErrorEnvelope{panicError}
			}
			var retained *Context
			app, e := New("/").Configure(WithConfig(TracingConfig{Enabled: true, DisplayErrorTraces: true}))
			if e != nil {
				t.Fatal(e)
			}
			app = app.WithRequestTeardown("retain", func(c *Context) error { retained = c; return nil }).Get("/", func() string { panic(panicError) })
			w := dispatchPipeline(app, "GET", "/")
			if w.Code != 500 || strings.Contains(w.Body.String(), "panic-secret") {
				t.Errorf("panic details exposed: %d %q", w.Code, w.Body.String())
			}
			recorded := retained.ExecutionError()
			if recorded == nil || recorded.Stage != StageRendering || !errors.Is(recorded, cause) {
				t.Fatalf("panic cause/stage lost: %v", recorded)
			}
			var marker *callbackPanicError
			if !errors.As(recorded, &marker) {
				t.Error("panic sanitization marker lost")
			}
		})
	}
}
