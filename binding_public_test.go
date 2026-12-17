package nancygx_test

import (
	"errors"
	"fmt"
	n "github.com/kunjee17/nancygx"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestBindingPublicRequestIntegration(t *testing.T) {
	type model struct {
		Name  string
		Count int
	}
	app := n.New("/").Post("/{Name}", func(c *n.Context) (n.Response, error) {
		v, e := n.Bind[model](c)
		if e != nil {
			var execution *n.ExecutionError
			if !errors.As(e, &execution) || execution.Stage != n.StageBinding || !errors.Is(e, n.ErrBinding) {
				t.Errorf("%v", e)
			}
			return n.Status(422), e
		}
		return n.Text(v.Name), nil
	})
	req := httptest.NewRequest("POST", "/route?Name=query", strings.NewReader("Name=form"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	app.ServeHTTP(w, req)
	if w.Code != 200 || w.Body.String() != "form" {
		t.Fatal(w)
	}
	req = httptest.NewRequest("POST", "/route?Count=secret-invalid", nil)
	w = httptest.NewRecorder()
	app.ServeHTTP(w, req)
	if w.Code != 500 || strings.Contains(w.Body.String(), "secret-invalid") {
		t.Fatal(w)
	}
}

func TestBindingPublicErrorPipeline(t *testing.T) {
	type model struct{ Count int }
	app := n.New("/").WithApplicationPipelines(n.Pipelines{OnError: n.Pipeline[n.ErrorHandler]{}.Add("binding", func(c *n.Context, e *n.ExecutionError) (*n.Response, error) {
		if e.Stage != n.StageBinding || !errors.Is(e, n.ErrConversion) {
			t.Errorf("%v", e)
		}
		r := n.Text("invalid fields")
		r.StatusCode = 422
		return &r, nil
	})}).Get("/", func(c *n.Context) (n.Response, error) { _, e := n.Bind[model](c); return n.Status(200), e })
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest("GET", "/?Count=private-input", nil))
	if w.Code != 422 || w.Body.String() != "invalid fields" {
		t.Fatal(w)
	}
}

func TestBindingPublicIncludeAndRequestIsolation(t *testing.T) {
	child, err := n.New("/").Post("/", func(c *n.Context) (n.Response, error) {
		type model struct{ Name string }
		v, e := n.Bind[model](c)
		return n.Text(v.Name), e
	}).Configure(n.WithConfig(n.BindingConfig{MaxFormBytes: 2}))
	if err != nil {
		t.Fatal(err)
	}
	parent, err := n.New("/").Include(child).Configure(n.WithConfig(n.BindingConfig{MaxFormBytes: 100}))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			name := fmt.Sprint(i)
			req := httptest.NewRequest("POST", "/?Name=query", strings.NewReader("Name="+name))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			parent.ServeHTTP(w, req)
			if w.Code != 200 || w.Body.String() != name {
				t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
			}
		}()
	}
	wg.Wait()
	req := httptest.NewRequest("POST", "/", strings.NewReader("Name=long"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	child.ServeHTTP(w, req)
	if w.Code != 500 {
		t.Fatal(w)
	}
}

func TestBindingStructuredPublicNative(t *testing.T) {
	type model struct {
		Name  string `json:"name" xml:"name"`
		Count int    `json:"count" xml:"count"`
	}
	app := n.New("/").Post("/", func(c *n.Context) (n.Response, error) {
		v, e := n.Bind[model](c, n.BindingOptions{BodyOnly: true})
		return n.Text(fmt.Sprintf("%s:%d", v.Name, v.Count)), e
	})
	server := httptest.NewServer(app)
	defer server.Close()
	for _, tc := range []struct{ media, body string }{{"text/json; charset=utf8", `{"name":"native","count":7}`}, {"application/vnd.test+xml", `<root><name>native</name><count>7</count></root>`}} {
		response, e := http.Post(server.URL, tc.media, strings.NewReader(tc.body))
		if e != nil {
			t.Fatal(e)
		}
		raw, e := io.ReadAll(response.Body)
		response.Body.Close()
		if e != nil || response.StatusCode != 200 || string(raw) != "native:7" {
			t.Fatal(response.StatusCode, string(raw), e)
		}
	}
}

func TestBindingStructuredReceivingLimitIsolation(t *testing.T) {
	for _, tc := range []struct{ media, raw string }{{"application/json", `{"Name":"scoped"}`}, {"application/xml", `<root><Name>scoped</Name></root>`}} {
		makeApp := func(limit int64) *n.Nancy {
			app := n.New("/").Post("/", func(c *n.Context) (n.Response, error) {
				v, e := n.Bind[struct{ Name string }](c)
				return n.Text(v.Name), e
			})
			var opt n.ConfigurationOption
			if tc.media == "application/json" {
				opt = n.WithConfig(n.JSONConfig{MaxBodyBytes: limit})
			} else {
				opt = n.WithConfig(n.XMLConfig{MaxBodyBytes: limit})
			}
			configured, e := app.Configure(opt)
			if e != nil {
				t.Fatal(e)
			}
			return configured
		}
		low, high := makeApp(1), makeApp(1024)
		var opt n.ConfigurationOption
		if tc.media == "application/json" {
			opt = n.WithConfig(n.JSONConfig{MaxBodyBytes: 1024})
		} else {
			opt = n.WithConfig(n.XMLConfig{MaxBodyBytes: 1024})
		}
		receivingHigh, e := n.New("/").Include(low).Configure(opt)
		if e != nil {
			t.Fatal(e)
		}
		if tc.media == "application/json" {
			opt = n.WithConfig(n.JSONConfig{MaxBodyBytes: 1})
		} else {
			opt = n.WithConfig(n.XMLConfig{MaxBodyBytes: 1})
		}
		receivingLow, e := n.New("/").Include(high).Configure(opt)
		if e != nil {
			t.Fatal(e)
		}
		for _, item := range []struct {
			app     *n.Nancy
			success bool
		}{{low, false}, {high, true}, {receivingHigh, true}, {receivingLow, false}, {high, true}, {low, false}} {
			server := httptest.NewServer(item.app)
			response, e := http.Post(server.URL, tc.media, strings.NewReader(tc.raw))
			if e != nil {
				server.Close()
				t.Fatal(e)
			}
			raw, e := io.ReadAll(response.Body)
			response.Body.Close()
			server.Close()
			if e != nil {
				t.Fatal(e)
			}
			if item.success {
				if response.StatusCode != 200 || string(raw) != "scoped" {
					t.Fatal(tc.media, response.StatusCode, string(raw))
				}
			} else if response.StatusCode != 500 {
				t.Fatal(tc.media, response.StatusCode, string(raw))
			}
		}
	}
}
