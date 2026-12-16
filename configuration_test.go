package nancygx

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestConfigurationDefaultsAndOverrides(t *testing.T) {
	n := New("/")
	j, e := Config[JSONConfig](n)
	if e != nil || j != DefaultJSONConfig() {
		t.Fatalf("default: %+v %v", j, e)
	}
	s, e := n.Configure(WithConfig(RequestConfig{ParameterLimit: 2}))
	if e != nil {
		t.Fatal(e)
	}
	r, _ := Config[RequestConfig](s)
	old, _ := Config[RequestConfig](n)
	if r.ParameterLimit != 2 || old.ParameterLimit != 1000 {
		t.Fatal(r, old)
	}
	if _, e = s.Configure(WithConfig(RequestConfig{})); !errors.Is(e, ErrDuplicateConfiguration) {
		t.Fatal(e)
	}
}

type customConfig struct {
	value int
	cause error
}

func (c customConfig) ValidateConfiguration() error { return c.cause }

type configInterface interface{ ValidateConfiguration() error }

func TestConfigurationSnapshotsAndCustomTypes(t *testing.T) {
	cause := errors.New("cause")
	n := New("/")
	if s, e := n.Configure(WithConfig(customConfig{cause: cause})); s != nil || !errors.Is(e, cause) || !errors.Is(e, ErrInvalidConfiguration) {
		t.Fatal(s, e)
	}
	p := &customConfig{value: 3}
	s, e := n.Configure(WithConfig[configInterface](p))
	if e != nil {
		t.Fatal(e)
	}
	v, e := Config[configInterface](s)
	if e != nil || v != p {
		t.Fatal(v, e)
	}
	if _, e = Config[*customConfig](s); !errors.Is(e, ErrMissingConfiguration) {
		t.Fatal(e)
	}
	p.value = 4
	v, _ = Config[configInterface](s)
	if v.(*customConfig).value != 4 {
		t.Fatal("caller ownership changed")
	}
	cloned, e := s.Configure()
	if e != nil || cloned == s {
		t.Fatal(cloned, e)
	}
	if _, e = Config[int]((*Nancy)(nil)); !errors.Is(e, ErrMissingConfiguration) {
		t.Fatal(e)
	}
	if n.ConfigurationValue(nil).Exists() {
		t.Fatal("nil key")
	}
}
func TestConfigurationProviders(t *testing.T) {
	n := New("/")
	calls := 0
	provider := func() (int, error) { calls++; return 7, nil }
	s, e := n.Configure(WithConfigDefault(provider))
	if e != nil || calls != 1 {
		t.Fatal(e, calls)
	}
	s, e = s.Configure(WithConfig("x"))
	if e != nil || calls != 1 {
		t.Fatal(e, calls)
	}
	v, e := Config[int](s.Clone())
	if e != nil || v != 7 || calls != 1 {
		t.Fatal(v, e, calls)
	}
	if _, e = s.Configure(WithConfigDefault(provider)); !errors.Is(e, ErrDuplicateConfiguration) {
		t.Fatal(e)
	}
	s, e = s.Configure(ReplaceConfigDefault(func() (int, error) { calls++; return 8, nil }))
	if e != nil {
		t.Fatal(e)
	}
	v, _ = Config[int](s)
	if v != 8 || calls != 2 {
		t.Fatal(v, calls)
	}
	s, e = n.Configure(WithConfigDefault(provider), WithConfig(9))
	if e != nil || calls != 2 {
		t.Fatal(e, calls)
	}
	v, _ = Config[int](s)
	if v != 9 {
		t.Fatal(v)
	}
	s, e = n.Configure(WithConfigDefault(func() (*customConfig, error) { return nil, nil }))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Config[*customConfig](s); !errors.Is(e, ErrMissingConfiguration) {
		t.Fatal(e)
	}
	cause := errors.New("provider")
	for _, o := range []ConfigurationOption{WithConfigDefault(func() (int, error) { return 0, cause }), WithConfigDefault(func() (int, error) { panic(cause) })} {
		if s, e = n.Configure(o); s != nil || !errors.Is(e, cause) || !errors.Is(e, ErrInvalidConfiguration) {
			t.Fatal(s, e)
		}
	}
	order := []string{}
	_, e = n.Configure(WithConfigDefault(func() (int, error) { order = append(order, "int"); return 1, nil }), WithConfigDefault(func() (string, error) { order = append(order, "string"); return "ok", nil }))
	if e != nil || !reflect.DeepEqual(order, []string{"int", "string"}) {
		t.Fatal(order, e)
	}
}
func TestConfigurationValidation(t *testing.T) {
	for _, o := range []ConfigurationOption{{}, WithConfig[any](nil), WithConfig((*int)(nil)), WithConfigDefault[int](nil), WithConfig(JSONConfig{Encoding: "ascii"}), WithConfig(JSONConfig{MaxDepth: 10001}), WithConfig(JSONConfig{MaxBodyBytes: -1}), WithConfig(XMLConfig{MaxDepth: -1}), WithConfig(RequestConfig{ParameterLimit: -1}), WithConfig(RequestConfig{ParameterLimit: 1000001}), WithConfig(DiagnosticsConfig{Path: "relative"}), WithConfig(DiagnosticsConfig{Path: "/a/../b"}), WithConfig(DiagnosticsConfig{Path: "/a?b"}), WithConfig(DiagnosticsConfig{CookieName: "bad name"}), WithConfig(DiagnosticsConfig{SlidingTimeout: -1}), WithConfig(RoutingConfig{PathPolicy: 99})} {
		if s, e := New("/").Configure(o); s != nil || !errors.Is(e, ErrInvalidConfiguration) {
			t.Fatalf("%#v: %v %v", o, s, e)
		}
	}
	for _, o := range []ConfigurationOption{ReplaceConfig(1), ReplaceConfigDefault(func() (int, error) { return 1, nil })} {
		if _, e := New("/").Configure(o); !errors.Is(e, ErrMissingConfiguration) {
			t.Fatal(e)
		}
	}
	n, e := New("/").Configure(WithConfig(JSONConfig{Encoding: "UTF8"}), WithConfig(XMLConfig{}), WithConfig(DiagnosticsConfig{}), WithConfig(RequestConfig{}))
	if e != nil {
		t.Fatal(e)
	}
	j, _ := Config[JSONConfig](n)
	x, _ := Config[XMLConfig](n)
	d, _ := Config[DiagnosticsConfig](n)
	r, _ := Config[RequestConfig](n)
	if j != DefaultJSONConfig() || x != DefaultXMLConfig() || d != DefaultDiagnosticsConfig() || r != DefaultRequestConfig() {
		t.Fatal(j, x, d, r)
	}
	if v, _ := Config[ViewConfig](n); v != DefaultViewConfig() {
		t.Fatal(v)
	}
	if v, _ := Config[TracingConfig](n); v != DefaultTracingConfig() {
		t.Fatal(v)
	}
}
func TestConfigurationRoutingAndQuery(t *testing.T) {
	child := New("/").Get("/X", func(c *Context) (string, error) {
		r, e := Config[RequestConfig](c)
		if e != nil {
			return "", e
		}
		_, e = c.Query()
		if e != nil {
			return "limited", nil
		}
		return fmt.Sprint(r.ParameterLimit), nil
	})
	a, e := New("/").Configure(WithConfig(RequestConfig{ParameterLimit: 2}), WithConfig(RoutingConfig{IgnoreCase: true}))
	if e != nil {
		t.Fatal(e)
	}
	a = a.Include(child)
	b := New("/").Include(child)
	for _, tc := range []struct {
		app    *Nancy
		url    string
		status int
		body   string
	}{{a, "/x?a=1&a=2", 200, "2"}, {a, "/x?a=1&a=2&a=3", 200, "limited"}, {b, "/x", 404, "Not found\n"}, {b, "/X", 200, "1000"}} {
		w := httptest.NewRecorder()
		tc.app.ServeHTTP(w, httptest.NewRequest("GET", tc.url, nil))
		if w.Code != tc.status || w.Body.String() != tc.body {
			t.Fatalf("%s: %d %q", tc.url, w.Code, w.Body.String())
		}
	}
	for _, count := range []int{1000, 1001} {
		c := newContext(httptest.NewRequest("GET", "/?"+strings.Repeat("a=1&", count), nil), Route{}, nil)
		d, e := c.Query()
		if count == 1000 {
			if e != nil || len(d["a"].([]string)) != 1000 {
				t.Fatal(d, e)
			}
		} else if d != nil || !errors.Is(e, ErrParameterLimit) {
			t.Fatal(d, e)
		}
	}
	c := a.newContext(httptest.NewRequest("GET", "/?&&a=1&&a=2&&", nil), Route{}, nil)
	d, e := c.Query()
	if e != nil || !reflect.DeepEqual(d["a"], []string{"1", "2"}) {
		t.Fatal(d, e)
	}
	d["a"].([]string)[0] = "changed"
	fresh, _ := c.Query()
	if fresh["a"].([]string)[0] != "1" {
		t.Fatal(fresh)
	}
	for _, raw := range []string{"%zz", "a=%ff"} {
		c.rawQuery = raw
		if d, e = c.Query(); d != nil || e == nil {
			t.Fatal(d, e)
		}
	}
	a = a.ExplicitHeadRouting(true).DisableMethodNotAllowedResponses(true)
	r, _ := Config[RoutingConfig](a)
	if r != a.Routing() || !r.ExplicitHeadRouting || !r.DisableMethodNotAllowedResponses {
		t.Fatal(r)
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			for range 10 {
				w := httptest.NewRecorder()
				a.ServeHTTP(w, httptest.NewRequest("GET", "/x?a=1", nil))
				if w.Code != 200 || w.Body.String() != "2" {
					t.Errorf("%d %q", w.Code, w.Body.String())
				}
			}
		})
	}
	wg.Wait()
}

type mismatchedConfiguration struct{}

func (mismatchedConfiguration) ConfigurationValue(reflect.Type) Value { return ValueOf("bad") }
func TestConfigurationSourceAndProviderEdges(t *testing.T) {
	if _, e := Config[int](mismatchedConfiguration{}); !errors.Is(e, ErrInvalidConfiguration) {
		t.Fatal(e)
	}
	if (*Context)(nil).ConfigurationValue(nil).Exists() {
		t.Fatal("nil context")
	}
	if v, e := Config[RequestConfig](&Context{}); e != nil || v != DefaultRequestConfig() {
		t.Fatal(v, e)
	}
	if _, e := New("/").Configure(WithConfigDefault(func() (int, error) { panic("private") })); !errors.Is(e, ErrInvalidConfiguration) || strings.Contains(e.Error(), "private") {
		t.Fatal(e)
	}
	n, e := New("/").Configure(WithConfig(1))
	if e != nil {
		t.Fatal(e)
	}
	n, e = n.Configure(ReplaceConfig(2))
	if e != nil {
		t.Fatal(e)
	}
	if v, _ := Config[int](n); v != 2 {
		t.Fatal(v)
	}
	if _, e = n.Configure(ReplaceConfigDefault(func() (int, error) { return 3, nil })); !errors.Is(e, ErrMissingConfiguration) {
		t.Fatal(e)
	}
}
func FuzzQueryPairLimit(f *testing.F) {
	f.Add("a=1&&a=2", uint8(2))
	f.Add("&&", uint8(1))
	f.Add("%ff&x", uint8(1))
	f.Fuzz(func(t *testing.T, raw string, limit uint8) {
		count := 0
		for _, s := range strings.Split(raw, "&") {
			if s != "" {
				count++
			}
		}
		if got := queryPairLimitExceeded(raw, int(limit)); got != (count > int(limit)) {
			t.Fatal(raw, limit, count, got)
		}
	})
}

func TestConfigurationHeadAndMethodPolicy(t *testing.T) {
	base := New("/").Get("/item", func() string { return "get" }).Head("/item", func() string { return "head" })
	configured, e := base.Configure(WithConfig(RoutingConfig{ExplicitHeadRouting: true, DisableMethodNotAllowedResponses: true}))
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		app    *Nancy
		method string
		status int
		length string
	}{{base, "HEAD", 200, "3"}, {configured, "HEAD", 200, "4"}, {base, "POST", 405, ""}, {configured, "POST", 404, ""}} {
		w := httptest.NewRecorder()
		tc.app.ServeHTTP(w, httptest.NewRequest(tc.method, "/item", nil))
		if w.Code != tc.status {
			t.Fatal(tc.method, w.Code)
		}
		if tc.length != "" && w.Header().Get("Content-Length") != tc.length {
			t.Fatal(w.Header())
		}
	}
}

func TestBuiltinLiteralDefaults(t *testing.T) {
	n := New("/")
	for _, want := range []any{
		JSONConfig{Encoding: "utf-8", RetainCasing: false, SerializeEnumToString: false, ExcludeNullValues: false, MaxBodyBytes: 1048576, MaxDepth: 64},
		XMLConfig{Encoding: "utf-8", EncodingEnabled: false, MaxBodyBytes: 1048576, MaxDepth: 64},
		ViewConfig{RuntimeDiscovery: false, RuntimeUpdates: false}, TracingConfig{Enabled: false, DisplayErrorTraces: false},
		DiagnosticsConfig{Enabled: false, Password: "", Path: "/_Nancy", CookieName: "__ncd", SlidingTimeout: 15 * time.Minute},
		RoutingConfig{IgnoreCase: false, PathPolicy: StrictPath, AllowOverlaps: false, ExplicitHeadRouting: false, DisableMethodNotAllowedResponses: false}, RequestConfig{ParameterLimit: 1000}, AdmissionConfig{MaxConcurrent: 0, MaxQueued: 0, QueueTimeout: 0, RequestTimeout: 0},
	} {
		got := n.ConfigurationValue(reflect.TypeOf(want))
		if !reflect.DeepEqual(got.Raw(), want) {
			t.Errorf("%T: %#v", want, got)
		}
	}
}
func TestPendingAndBuiltinProviderOrder(t *testing.T) {
	var order []string
	n, err := New("/").Configure(
		WithConfigDefault(func() (int, error) { t.Error("superseded"); return 0, nil }),
		ReplaceConfigDefault(func() (int, error) { order = append(order, "replacement"); return 2, nil }),
		WithConfigDefault(func() (RequestConfig, error) {
			order = append(order, "builtin")
			return RequestConfig{ParameterLimit: 3}, nil
		}),
		WithConfigDefault(func() (string, error) { order = append(order, "string"); return "ok", nil }),
	)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(order, []string{"replacement", "builtin", "string"}) {
		t.Fatal(order)
	}
	if v, _ := Config[RequestConfig](n); v.ParameterLimit != 3 {
		t.Fatal(v)
	}
	_, err = New("/").Configure(WithConfigDefault(func() (RequestConfig, error) { t.Error("shadowed"); return RequestConfig{}, nil }), WithConfig(RequestConfig{ParameterLimit: 4}))
	if err != nil {
		t.Fatal(err)
	}
}
