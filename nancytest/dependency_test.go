package nancytest_test

import (
	"context"
	nancy "github.com/kunjee17/nancygx"
	"github.com/kunjee17/nancygx/nancytest"
	"net/http"
	"sync"
	"testing"
)

func TestDependencyBuilderConcurrent(t *testing.T) {
	n := nancy.New("/").Get("/", func(c *nancy.Context) string {
		v, e := nancy.Resolve[string](c)
		if e != nil {
			t.Error(e)
		}
		return v
	})
	a, e := n.Build(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	client := nancytest.New(a)
	base := client.Request(http.MethodGet, "/")
	first := nancytest.WithDependency(base, "first")
	second := nancytest.WithDependency(first, "second")
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, tt := range []struct {
				b    *nancytest.RequestBuilder
				want string
			}{{first, "first"}, {second, "second"}} {
				r, e := tt.b.Do()
				if e != nil {
					t.Error(e)
					continue
				}
				if string(r.Body) != tt.want {
					t.Error(string(r.Body))
				}
			}
		}()
	}
	wg.Wait()
}

func TestDependencyBuilderBareNancy(t *testing.T) {
	n := nancy.New("/").Get("/", func(c *nancy.Context) string {
		v, e := nancy.Resolve[string](c)
		if e != nil {
			t.Error(e)
		}
		return v
	})
	b := nancytest.WithDependency(nancytest.New(n).Request("GET", "/"), "bare")
	r, e := b.Do()
	if e != nil {
		t.Fatal(e)
	}
	if string(r.Body) != "bare" {
		t.Fatal(string(r.Body))
	}
}
