package nancygx_test

import (
	"errors"
	nancy "github.com/kunjee17/nancygx"
	"github.com/kunjee17/nancygx/internal/corefixture"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestCatalogExternalOrderAndCauses(t *testing.T) {
	var order []string
	factory := func(id string) nancy.ModuleFactory {
		return func() (*nancy.Nancy, error) { order = append(order, id); return nancy.New("/" + id), nil }
	}
	ext := func(id string) nancy.Extension {
		return func(n *nancy.Nancy) (*nancy.Nancy, error) { order = append(order, id); return n, nil }
	}
	base := nancy.New("/")
	original := nancy.NewCatalog().Module("a", factory("old")).Module("b", factory("b")).Extension("a", ext("e-old")).Extension("b", ext("e-b"))
	catalog := original.ReplaceModule("a", factory("a")).ReplaceExtension("a", ext("e-a")).Module("external", corefixture.Module).Extension("external", corefixture.Extension)
	app, err := catalog.Build(base)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(order, []string{"a", "b", "e-a", "e-b"}) {
		t.Fatal(order)
	}
	for _, path := range []string{"/external/", "/extended"} {
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatal(w)
		}
	}
	if len(base.Routes()) != 0 {
		t.Fatal("base changed")
	}
	order = nil
	oldApp, err := original.Build(base)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(order, []string{"old", "b", "e-old", "e-b"}) || len(oldApp.Modules()) != 3 {
		t.Fatal(order, oldApp.Modules())
	}
	order = nil
	if _, err := catalog.Build(base); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(order, []string{"a", "b", "e-a", "e-b"}) {
		t.Fatal(order)
	}
	cause := errors.New("cause")
	for _, c := range []*nancy.Catalog{nancy.NewCatalog().Module("panic", func() (*nancy.Nancy, error) { panic(cause) }), nancy.NewCatalog().Extension("panic", func(*nancy.Nancy) (*nancy.Nancy, error) { panic(cause) })} {
		if _, err := c.Build(base); !errors.Is(err, cause) {
			t.Fatalf("panic cause lost: %v", err)
		}
	}
	_, err = nancy.NewCatalog().Module("broken", func() (*nancy.Nancy, error) { return nil, cause }).Module("later", func() (*nancy.Nancy, error) { t.Fatal("later ran"); return nil, nil }).Build(base)
	if !errors.Is(err, cause) {
		t.Fatal(err)
	}
	_, err = nancy.NewCatalog().Extension("broken", func(*nancy.Nancy) (*nancy.Nancy, error) { return nil, cause }).Build(base)
	if !errors.Is(err, cause) {
		t.Fatal(err)
	}
	for _, c := range []*nancy.Catalog{nancy.NewCatalog().Module("nil", func() (*nancy.Nancy, error) { return nil, nil }), nancy.NewCatalog().Module("conflict", func() (*nancy.Nancy, error) { return nancy.New("/").WithID("other"), nil }), nancy.NewCatalog().Module("panic", func() (*nancy.Nancy, error) { panic(cause) }), nancy.NewCatalog().Extension("nil", func(*nancy.Nancy) (*nancy.Nancy, error) { return nil, nil })} {
		if _, err := c.Build(base); err == nil {
			t.Fatal("accepted invalid build")
		}
	}
	if _, err := catalog.Build(nil); !errors.Is(err, nancy.ErrInvalidModule) {
		t.Fatal(err)
	}
}
