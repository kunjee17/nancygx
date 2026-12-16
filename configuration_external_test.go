package nancygx_test

import (
	"fmt"
	n "github.com/kunjee17/nancygx"
	"net/http/httptest"
	"testing"
)

func TestConfigurationPublicCallbacksInheritParent(t *testing.T) {
	check := func(c *n.Context) error {
		v, e := n.Config[n.RequestConfig](c)
		if e != nil {
			return e
		}
		if v.ParameterLimit != 3 {
			return fmt.Errorf("wrong limit: %d", v.ParameterLimit)
		}
		return nil
	}
	child := n.New("/").Before(func(c *n.Context) *n.Response {
		if e := check(c); e != nil {
			r := n.Status(500)
			return &r
		}
		return nil
	}).Get("/item", func(c *n.Context) (string, error) { return "parent", check(c) }, n.When(func(c *n.Context) (bool, error) { return true, check(c) }))
	app, e := n.New("/").Configure(n.WithConfig(n.RequestConfig{ParameterLimit: 3}))
	if e != nil {
		t.Fatal(e)
	}
	app = app.Include(child).WithMatcher(func(c *n.Context, r n.Route, next n.MatchNext) (n.RouteMatch, bool, error) {
		if e := check(c); e != nil {
			return n.RouteMatch{}, false, e
		}
		return next()
	})
	app = app.WithResolver(func(c *n.Context, candidates []n.RouteCandidate) (int, error) { return 0, check(c) })
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "/item", nil))
	if w.Code != 200 || w.Body.String() != "parent" {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
}
