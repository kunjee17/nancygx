package nancygx

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestRouteMetadataAndDescriptions(t *testing.T) {
	app := New("/").Get("/{id}", func() string { return "ok" }, Named("item"), Description("Item"), WithMetadata(42))
	r := app.Routes()[0]
	if r.Name != "item" || r.Description != "Item" {
		t.Fatal(r)
	}
	if v, ok := Metadata[int](r); !ok || v != 42 {
		t.Fatal(v, ok)
	}
	if _, ok := Metadata[int64](r); ok {
		t.Fatal("converted")
	}
	if (RouteMetadata{}).Lookup(reflect.TypeFor[int]()).Exists() {
		t.Fatal("zero")
	}
	_ = map[Route]bool{r: true}
}
func TestMetadataModulesFromTaggedFixtures(t *testing.T) {
	calls := 0
	input := map[string]MetadataFactory{"item": func(r Route) (any, error) { calls++; return r.Path, nil }}
	base := New("/m").WithID("m")
	registered := base.WithMetadataModule(MetadataModule{ModuleID: "m", Routes: input})
	app := registered.Get("/{id}", func() string { return "ok" }, Named("item"))
	input["item"] = nil
	app = app.Post("/{id}", func() string { return "ok" }, Named("item"))
	if calls != 2 {
		t.Fatal(calls)
	}
	parent := New("/").Include(app)
	for _, r := range parent.Modules()[1].Routes {
		if v, ok := Metadata[string](r); !ok || v != "/m/{id}" {
			t.Fatal(v, ok)
		}
	}
	if len(base.Routes()) != 0 {
		t.Fatal("mutated")
	}
	_ = parent.WithRouting(parent.Routing()).Before(func(*Context) *Response { return nil }).Routes()
	if calls != 2 {
		t.Fatal(calls)
	}
}

func TestMetadataInvalidRegistrations(t *testing.T) {
	for _, f := range []func(){
		func() { New("/").Get("/", func() string { return "" }, Named("")) },
		func() { New("/").Get("/", func() string { return "" }, Named("x"), Named("y")) },
		func() { New("/").Get("/", func() string { return "" }, Description("x\n")) },
		func() { New("/").Get("/", func() string { return "" }, Description(""), Description("")) },
		func() { New("/").Get("/", func() string { return "" }, Description(strings.Repeat("x", 8193))) },
		func() { New("/").Get("/", func() string { return "" }, WithMetadata(1), WithMetadata(2)) },
		func() { New("/").Get("/", func() string { return "" }, WithMetadata[any](nil)) },
		func() { New("/").Get("/", func() string { return "" }, WithMetadata((*int)(nil))) },
		func() { New("/").WithMetadataModule(MetadataModule{ModuleID: "missing"}) },
	} {
		expectPanicIs(t, ErrInvalidRegistration, f)
	}
	base := New("/").WithID("m").Get("/", func() string { return "" }, Named("x"), WithMetadata(1))
	for _, factory := range []MetadataFactory{nil, func(Route) (any, error) { return 2, nil }, func(Route) (any, error) { return nil, errors.New("failed") }, func(Route) (any, error) { panic("failed") }} {
		expectPanicIs(t, ErrInvalidRegistration, func() {
			base.WithMetadataModule(MetadataModule{ModuleID: "m", Routes: map[string]MetadataFactory{"x": factory}})
		})
	}
	if v, _ := Metadata[int](base.Routes()[0]); v != 1 {
		t.Fatal(v)
	}
}
func TestMetadataInterfaceKeysAndSnapshotIdentity(t *testing.T) {
	calls := 0
	base := New("/m").WithID("m").Get("/{id}", func() string { return "" }, Named("x"), WithMetadata(true))
	provider := MetadataModule{ModuleID: "m", Type: reflect.TypeFor[fmt.Stringer](), Routes: map[string]MetadataFactory{"x": func(r Route) (any, error) { calls++; return metadataText(r.ModuleID), nil }, "unknown": func(Route) (any, error) { t.Fatal("unknown invoked"); return nil, nil }}}
	app := New("/").Include(base).WithMetadataModule(provider)
	r := app.Modules()[1].Routes[0]
	if v, ok := Metadata[fmt.Stringer](r); !ok || v.String() != "m" {
		t.Fatal(v, ok)
	}
	if _, ok := Metadata[metadataText](r); ok {
		t.Fatal("widening")
	}
	if _, ok := Metadata[fmt.Stringer](base.Routes()[0]); ok {
		t.Fatal("base mutated")
	}
	clone := base.WithMetadataModule(provider).Clone().WithID("other")
	if v, _ := Metadata[fmt.Stringer](clone.Routes()[0]); v.String() != "other" {
		t.Fatal(v)
	}
	if calls != 3 {
		t.Fatal(calls)
	}
	expectPanicIs(t, ErrInvalidRegistration, func() {
		base.WithMetadataModule(MetadataModule{ModuleID: "m", Type: reflect.TypeFor[int](), Routes: provider.Routes})
	})
	expectPanicIs(t, ErrInvalidRegistration, func() { app.WithMetadataModule(provider) })
	nilApp := base.WithMetadataModule(MetadataModule{ModuleID: "m", Routes: map[string]MetadataFactory{"x": func(Route) (any, error) { return (*int)(nil), nil }}})
	if nilApp.Routes()[0].Metadata.Lookup(reflect.TypeFor[*int]()).Exists() {
		t.Fatal("nil stored")
	}
}

type metadataText string

func (m metadataText) String() string { return string(m) }

func TestMetadataConflictAndExtensionViews(t *testing.T) {
	app := New("/").WithID("m").WithRouting(RoutingConfig{AllowOverlaps: true}).Get("/{id}", func() string { return "a" }, Named("x")).Get("/{other}", func() string { return "b" }, Named("x"))
	app = app.WithMetadataModule(MetadataModule{ModuleID: "m", Routes: map[string]MetadataFactory{"x": func(Route) (any, error) { return 7, nil }}})
	conflicts := app.RouteConflicts()
	for _, r := range []Route{conflicts[0].First, conflicts[0].Second} {
		if v, ok := Metadata[int](r); !ok || v != 7 {
			t.Fatal(v, ok)
		}
	}
	conflicts[0].First.Name = "changed"
	if app.RouteConflicts()[0].First.Name != "x" {
		t.Fatal("conflict mutated")
	}
	app = app.WithMatcher(func(_ *Context, r Route, next MatchNext) (RouteMatch, bool, error) {
		if v, ok := Metadata[int](r); !ok || v != 7 {
			t.Fatal(v, ok)
		}
		return next()
	}).WithResolver(func(_ *Context, rs []RouteCandidate) (int, error) {
		selected := 0
		for i, r := range rs {
			if r.Route.Path == "/{id}" {
				selected = i
			}
			if v, ok := Metadata[int](r.Route); !ok || v != 7 {
				t.Fatal(v, ok)
			}
		}
		return selected, nil
	})
	c := httptest.NewRecorder()
	app.ServeHTTP(c, httptest.NewRequest("GET", "/one", nil))
	if c.Code != 200 || c.Body.String() != "a" {
		t.Fatal(c)
	}
}

func TestMetadataInspectionDoesNotInvokePipeline(t *testing.T) {
	object := &struct{ Value int }{1}
	fail := func() { t.Error("pipeline invoked during registration or inspection") }
	base := New("/").WithID("m").WithState(func(*Context) (any, error) { fail(); return nil, nil }).Before(func(*Context) *Response { fail(); return nil }).Get("/", func() string { fail(); return "" }, Named("x"), WithMetadata(object))
	calls := 0
	app := base.WithMetadataModule(MetadataModule{ModuleID: "m", Routes: map[string]MetadataFactory{"x": func(Route) (any, error) { calls++; return "compiled", nil }}})
	for i := 0; i < 3; i++ {
		_ = app.Routes()
		_ = app.Modules()
		_ = app.RouteConflicts()
		_ = app.Clone().WithID("m").WithState(func(*Context) (any, error) { fail(); return nil, nil }).ExplicitHeadRouting(true).Before(func(*Context) *Response { fail(); return nil })
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	object.Value = 2
	got, ok := Metadata[*struct{ Value int }](app.Routes()[0])
	if !ok || got != object || got.Value != 2 {
		t.Fatal("caller object ownership", got, ok)
	}
}

func TestAnonymousNestedIncludeModuleViews(t *testing.T) {
	handler := func() string { return "ok" }
	a := New("/").Get("/a", handler)
	nested := New("/").Include(New("/child").Get("/b", handler))
	before := New("/").Include(a)
	app := before.Include(nested)
	for _, snapshot := range []*Nancy{app, app.Clone(), New("/outer").Include(app)} {
		modules := snapshot.Modules()
		offset := 0
		if snapshot.Prefix() == "/outer" {
			offset = 1
		}
		if len(modules) != 4+offset {
			t.Fatal(modules)
		}
		for i, want := range [][]string{nil, {"/a"}, nil, {"/child/b"}} {
			got := modules[i+offset]
			if got.ID != "" {
				t.Fatal(got)
			}
			prefix := "/"
			if i == 3 {
				prefix = "/child"
			}
			if got.Prefix != prefix || len(got.Routes) != len(want) {
				t.Fatal(i, got, want)
			}
			for j, path := range want {
				r := got.Routes[j]
				if r.Path != path || r.Module != prefix || r.ModuleID != "" || r.Method != "GET" {
					t.Fatal(i, r)
				}
			}
		}
	}
	if modules := before.Modules(); len(modules) != 2 || len(modules[1].Routes) != 1 || modules[1].Routes[0].Path != "/a" {
		t.Fatal(modules)
	}
	if len(a.Modules()) != 1 || len(nested.Modules()) != 2 {
		t.Fatal("inputs mutated")
	}
}
