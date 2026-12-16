package nancygx_test

import (
	"errors"
	n "github.com/kunjee17/nancygx"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPublicPipelineErrorContract(t *testing.T) {
	sentinel := errors.New("private-secret")
	for _, stage := range []n.ExecutionStage{n.StageBinding, n.StageRendering} {
		var retained *n.Context
		app := n.New("/").WithApplicationPipelines(n.Pipelines{OnError: n.Pipeline[n.ErrorHandler]{}.Add("recover", func(c *n.Context, e *n.ExecutionError) (*n.Response, error) {
			retained = c
			if e.Stage != stage || !errors.Is(e, sentinel) {
				t.Fatal(e)
			}
			r := n.Text("public").WithStatus(422)
			return &r, nil
		})}).Get("/", func() (string, error) { return "", &n.ExecutionError{Stage: stage, Cause: sentinel} })
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		if w.Code != 422 || w.Body.String() != "public" {
			t.Fatal(w.Code, w.Body.String())
		}
		copy := retained.ExecutionError()
		copy.Stage = n.StageRouting
		if retained.ExecutionError().Stage != stage {
			t.Fatal("exposed error state")
		}
	}
	var _ n.Middleware = func(next http.Handler) http.Handler { return next }
}
