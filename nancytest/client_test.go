package nancytest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	nancy "github.com/kunjee17/nancygx"
	"github.com/kunjee17/nancygx/nancytest"
	"io"
	"net/http"
	"slices"
	"sync"
	"testing"
)

func TestClientResponsesAndOverrides(t *testing.T) {
	c := nancytest.New(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Set-Cookie", "a=1")
		w.Header().Add("Set-Cookie", "b=2")
		w.WriteHeader(201)
		w.Write([]byte{0, 255})
	}))
	r, e := c.Request("GET", "/").Do()
	if e != nil {
		t.Fatal(e)
	}
	r.AssertStatus(t, 201)
	r.AssertBytes(t, []byte{0, 255})
	r.AssertHeaderValues(t, "Set-Cookie", "a=1", "b=2")
}

func TestRequestInputsReachHandler(t *testing.T) {
	type key struct{}
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), key{}, "marker"))
	cancel()
	var seen []*http.Request
	var bodies [][]byte
	c := nancytest.New(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r)
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, b)
	}))
	body := []byte{0, 255, 1}
	cookie := &http.Cookie{Name: "c", Value: "v", Path: "/", HttpOnly: true}
	b := c.Request("POST", "/x?raw=%252F").Query("n", "one").Query("n", "two").Query("literal", "+").Header("X-A", "one").Header("X-A", "two").Header("Cookie", "a=1").Header("Cookie", "b=2").Cookie(cookie).Body(body).Secure(true).Context(ctx)
	body[0] = 9
	cookie.Value = "changed"
	for range 2 {
		if _, err := b.Do(); err != nil {
			t.Fatal(err)
		}
	}
	for i, r := range seen {
		if r.Method != "POST" || r.RequestURI != "/x?raw=%252F&n=one&n=two&literal=%2B" || r.URL.RawQuery != "raw=%252F&n=one&n=two&literal=%2B" {
			t.Fatalf("request: %+v", r)
		}
		if !bytes.Equal(bodies[i], []byte{0, 255, 1}) || !slices.Equal(r.Header.Values("X-A"), []string{"one", "two"}) || !slices.Equal(r.Header.Values("Cookie"), []string{"a=1", "b=2", "c=v"}) || len(r.Cookies()) != 3 || r.TLS == nil || r.URL.Scheme != "https" || r.Context().Value(key{}) != "marker" || r.Context().Err() != context.Canceled {
			t.Fatalf("inputs lost: %+v body %v", r, bodies[i])
		}
		for j, want := range [][2]string{{"a", "1"}, {"b", "2"}, {"c", "v"}} {
			if got := r.Cookies()[j]; got.Name != want[0] || got.Value != want[1] {
				t.Fatalf("cookie %d: %+v", j, got)
			}
		}
	}
	seen[0].Header.Set("X-A", "mutated")
	if seen[1].Header.Get("X-A") != "one" {
		t.Fatal("shared headers")
	}
	plain, e := b.Secure(false).Header("Host", "example.org").Do()
	if e != nil {
		t.Fatal(e)
	}
	if plain.Request.TLS != nil || plain.Request.URL.Scheme != "http" || plain.Request.Host != "example.org" {
		t.Fatal("transport metadata")
	}
}
func TestBuilderRejectsInvalidRequests(t *testing.T) {
	calls := 0
	c := nancytest.New(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { calls++ }))
	for _, b := range []*nancytest.RequestBuilder{c.Request("bad method", "/"), c.Request("", "/"), c.Request("GET", "%"), c.Request("GET", ""), c.Request("GET", "/").Context(nil), c.Request("GET", "/").Cookie(nil), c.Request("GET", "/").Cookie(&http.Cookie{Name: "bad name"}), c.Request("GET", "/").Header("Host", "a").Header("Host", "b"), c.Request("GET", "/").State("bad id", nil)} {
		if _, e := b.Do(); !errors.Is(e, nancytest.ErrInvalidRequest) {
			t.Fatalf("want invalid request, got %v", e)
		}
	}
	if calls != 0 {
		t.Fatal("invalid request dispatched")
	}
	if _, e := c.Do(nil); !errors.Is(e, nancytest.ErrInvalidRequest) {
		t.Fatal(e)
	}
}
func TestPanicPropagates(t *testing.T) {
	defer func() {
		if recover() != "raw panic" {
			t.Error("handler panic suppressed")
		}
	}()
	nancytest.New(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("raw panic") })).Request("GET", "/").Do()
}
func TestNilHandlersRejected(t *testing.T) {
	var h http.HandlerFunc
	for _, handler := range []http.Handler{nil, h} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("nil handler accepted")
				}
			}()
			nancytest.New(handler)
		}()
	}
}
func TestStateOverridesConcurrent(t *testing.T) {
	app := nancy.New("/").WithID("m").WithState(func(*nancy.Context) (any, error) { return "factory", nil }).Get("/", func(c *nancy.Context) string { return fmt.Sprint(c.ModuleState) })
	client := nancytest.New(app)
	base := client.Request("GET", "/")
	r, _ := base.State("m", nil).Do()
	r.AssertBody(t, "<nil>")
	r, _ = base.Do()
	r.AssertBody(t, "factory")
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			want := fmt.Sprint(i)
			r, e := base.State("m", want).Do()
			if e != nil {
				t.Error(e)
				return
			}
			r.AssertBody(t, want)
		})
	}
	wg.Wait()
	r, _ = base.Do()
	r.AssertBody(t, "factory")
}

type reporter struct {
	helpers  int
	messages []string
}

func (r *reporter) Helper()                   { r.helpers++ }
func (r *reporter) Errorf(f string, a ...any) { r.messages = append(r.messages, fmt.Sprintf(f, a...)) }
func TestAssertionsReportMismatches(t *testing.T) {
	r, _ := nancytest.New(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })).Request("GET", "/").Do()
	p := &reporter{}
	r.AssertStatus(p, 201)
	r.AssertBody(p, "bad")
	r.AssertBytes(p, []byte("bad"))
	r.AssertHeader(p, "X", "bad")
	r.AssertHeaderValues(p, "X", "bad")
	var empty *nancytest.Result
	empty.AssertStatus(p, 200)
	if p.helpers != 6 || len(p.messages) != 6 {
		t.Fatalf("reporter %+v", p)
	}
	r.Recorder.Body.Reset()
	r.AssertBody(t, "ok")
}
func ExampleClient() {
	app := nancy.New("/").Get("/", func() string { return "hello" })
	r, err := nancytest.New(app).Request("GET", "/").Do()
	if err != nil {
		panic(err)
	}
	fmt.Println(r.Response.StatusCode, string(r.Body))
	// Output: 200 hello
}

func TestRawRequestEscapeHatch(t *testing.T) {
	body := io.NopCloser(bytes.NewReader([]byte("raw")))
	req, _ := http.NewRequest("POST", "http://example.org/raw?x=%252F", body)
	req.Header["X-Malformed"] = []string{"contains\r\nraw"}
	client := nancytest.New(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { b, _ := io.ReadAll(r.Body); w.Write(b) }))
	result, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if result.Request != req || result.Request.Body != body || result.Request.Header.Get("X-Malformed") != "contains\r\nraw" {
		t.Fatal("raw request replaced")
	}
	result.AssertBody(t, "raw")
}
