package nancygx_test

import (
	n "github.com/kunjee17/nancygx"
	"github.com/kunjee17/nancygx/nancytest"
	"testing"
)

func TestAllHTTPVerbConveniences(t *testing.T) {
	for _, prefix := range []string{"/", "/api"} {
		app := n.New(prefix).ExplicitHeadRouting(true)
		handler := func() string { return "ok" }
		app = app.Get("/", handler).Post("/", handler).Put("/", handler).Patch("/", handler).Delete("/", handler).Head("/", handler).Options("/", handler)
		app = n.New("/").Include(app)
		target := prefix
		if prefix != "/" {
			target += "/"
		}
		client := nancytest.New(app)
		for _, verb := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"} {
			r, err := client.Request(verb, target).Query("ignored", "1").Do()
			if err != nil || r.Response.StatusCode != 200 {
				t.Fatalf("%s %s: %v %v", verb, target, r, err)
			}
		}
		r, err := client.Request("TRACE", target).Do()
		if err != nil || r.Response.StatusCode != 405 {
			t.Fatalf("wrong verb: %v %v", r, err)
		}
		r, err = client.Request("GET", target+"unknown").Do()
		if err != nil || r.Response.StatusCode != 404 {
			t.Fatalf("unknown path: %v %v", r, err)
		}
	}
}
func TestCapturedModulePrefixes(t *testing.T) {
	app := n.New("/").Include(n.New("/owners/{owner}").WithID("owners").WithState(func(c *n.Context) (any, error) { return c.Params["owner"], nil }).Get("/{file}.html", func(c *n.Context) string { return c.ModuleState.(string) + ":" + c.Params["file"] }))
	r, err := nancytest.New(app).Request("GET", "/owners/alice/report.html").Query("owner", "mallory").Do()
	if err != nil || r.Response.StatusCode != 200 || string(r.Body) != "alice:report" {
		t.Fatalf("prefix: %v %v", r, err)
	}
}

func TestLiteralParenthesesInRoutesAndPrefixes(t *testing.T) {
	for _, tt := range []struct{ prefix, path, target string }{
		{"/", "/a(b/c)", "/a%28b/c%29"},
		{"/", "/a(b", "/a%28b"},
		{"/", "/a)b", "/a%29b"},
		{"/a(b/c)", "/tail", "/a%28b/c%29/tail"},
		{"/a(b", "/tail", "/a%28b/tail"},
		{"/a)b", "/tail", "/a%29b/tail"},
		{"/a(b", "/c)", "/a%28b/c%29"},
		{"/a(", "/{name}).html", "/a%28/report%29.html"},
	} {
		t.Run(tt.prefix+tt.path, func(t *testing.T) {
			defer func() {
				if err := recover(); err != nil {
					t.Errorf("literal registration panic: %v", err)
				}
			}()
			app := n.New(tt.prefix).Get(tt.path, func() string { return "literal" })
			r, err := nancytest.New(app).Request("GET", tt.target).Do()
			if err != nil || r.Response.StatusCode != 200 || string(r.Body) != "literal" {
				t.Errorf("literal request: %v %v", r, err)
			}
		})
	}
}
