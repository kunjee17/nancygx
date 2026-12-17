package nancygx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func bindingContext(raw string) *Context {
	c := newContext(httptest.NewRequest("POST", "/?Name=query&Tags=q1&Tags=q2", strings.NewReader(raw)), Route{}, map[string]string{"Name": "route"})
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.scope = &requestScope{}
	return c
}
func TestBindingSourcePrecedence(t *testing.T) {
	type model struct {
		Name string
		Tags []string
	}
	v, e := Bind[model](bindingContext("Name=form&Tags=f1&Tags=f2"))
	if e != nil || v.Name != "form" || strings.Join(v.Tags, ",") != "f1,f2" {
		t.Fatalf("%+v %v", v, e)
	}
}
func TestBindIntoPolicies(t *testing.T) {
	type child struct {
		ID   int
		Name string
	}
	type model struct {
		Child *child
		Count int
	}
	old := &child{ID: 8, Name: "old"}
	m := model{old, 3}
	c := bindingContext("Child.Name=new&Count=bad")
	if e := BindInto(c, &m); !errors.Is(e, ErrConversion) || m.Child != old || old.Name != "old" {
		t.Fatalf("atomic %+v %v", m, e)
	}
	if e := BindInto(c, &m, BindingOptions{IgnoreErrors: true, Exclude: []string{"Child.ID"}}); e != nil || m.Child.Name != "new" || m.Child.ID != 8 || old.Name != "old" {
		t.Fatalf("policy %+v %v", m, e)
	}
}

func TestBindingNestedCollections(t *testing.T) {
	type item struct {
		ID   int
		Name string
	}
	type model struct {
		Items   []item
		Tags    []string
		Address *struct{ City string }
	}
	m := model{Items: []item{{ID: 7, Name: "old"}, {ID: 9, Name: "tail"}}}
	if e := BindInto(bindingContext("Items[9].Name=new&Address.City=x&Tags_8=a&Tags_99=b"), &m, BindingOptions{Exclude: []string{"Items[].ID"}}); e != nil || m.Items[0].Name != "new" || m.Items[0].ID != 7 || m.Items[1].Name != "tail" || m.Address.City != "x" || strings.Join(m.Tags, ",") != "a,b" {
		t.Fatalf("%+v %v", m, e)
	}
	v, e := Bind[[]item](bindingContext("Name[9]=a&Name_88=b"))
	if e != nil || len(v) != 2 || v[1].Name != "b" {
		t.Fatalf("%+v %v", v, e)
	}
}
func TestBindingPresenceAndConversions(t *testing.T) {
	type model struct {
		Name   string
		Flag   bool
		Count  int8
		Alias  string `bind:"wire"`
		Secret string `bind:"-"`
	}
	for _, raw := range []string{"Flag=on&Flag=false&Name=&wire=yes", "Count=128", "Count=", "Flag=bad", "Name=a&Name=b"} {
		v, e := Bind[model](bindingContext(raw))
		if raw == "Flag=on&Flag=false&Name=&wire=yes" {
			if e != nil || !v.Flag || v.Name != "" || v.Alias != "yes" {
				t.Fatalf("%+v %v", v, e)
			}
		} else if e == nil {
			t.Fatal(raw)
		}
	}
}
func TestBindingBodyOnly(t *testing.T) {
	type model struct{ Name string }
	v, e := Bind[model](bindingContext(""), BindingOptions{BodyOnly: true})
	if e != nil || v.Name != "" {
		t.Fatalf("%+v %v", v, e)
	}
}
func FuzzBindingFields(f *testing.F) {
	f.Add("Items[9].Name", "x")
	f.Add("Secret", "bad")
	f.Fuzz(func(t *testing.T, key, value string) {
		if len(key) > 5000 || len(value) > 5000 {
			return
		}
		type model struct {
			Secret string `bind:"-"`
			Items  []struct{ Name string }
		}
		m := model{Secret: "protected"}
		c := bindingContext("")
		c.rawQuery = ""
		c.Params = map[string]string{key: value}
		c.RouteValues = nil
		_ = BindInto(c, &m)
		if m.Secret != "protected" {
			t.Fatal("protected field changed")
		}
	})
}

type bindingCountingBody struct {
	reads  int
	reader io.Reader
}

func (b *bindingCountingBody) Read(p []byte) (int, error) { b.reads++; return b.reader.Read(p) }
func (b *bindingCountingBody) Close() error               { panic("host body must remain open") }
func TestBindingBodyCacheAndLimits(t *testing.T) {
	type model struct{ Name string }
	c := bindingContext("Name=form")
	body := &bindingCountingBody{reader: strings.NewReader("Name=form")}
	c.Request.Body = body
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := Bind[model](c)
			if e != nil || v.Name != "form" {
				t.Errorf("%+v %v", v, e)
			}
		}()
	}
	wg.Wait()
	if body.reads != 2 {
		t.Fatalf("read calls %d", body.reads)
	}
	for _, raw := range []string{"Name=%xx", "Name=%ff", "Name=x;bad=y", "Name..x=a", "Name[xx]=x", "Name[1000001]=x"} {
		c := bindingContext(raw)
		if _, e := Bind[model](c); e == nil {
			t.Error(raw)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c.Request = c.Request.WithContext(ctx)
	if _, e := Bind[model](c); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	c.Request = c.Request.WithContext(context.Background())
	c.scope.closed = true
	if _, e := Bind[model](c); !errors.Is(e, ErrRequestScopeClosed) {
		t.Fatal(e)
	}
	c = bindingContext("Name=x")
	c.configuration, _ = New("/").Configure(WithConfig(BindingConfig{MaxFormBytes: 5}))
	if _, e := Bind[model](c); !errors.Is(e, ErrBindingLimit) {
		t.Fatal(e)
	}
	c = bindingContext("")
	c.rawQuery = "Name=long"
	c.configuration, _ = New("/").Configure(WithConfig(BindingConfig{MaxQueryBytes: 3}))
	if _, e := Bind[model](c); !errors.Is(e, ErrBindingLimit) {
		t.Fatal(e)
	}
	c = bindingContext("Name=x")
	c.Request.Header.Set("Content-Type", "application/jsonp")
	if _, e := Bind[model](c); !errors.Is(e, ErrUnsupportedBinding) {
		t.Fatal(e)
	}
}
func TestBindingConfigValidation(t *testing.T) {
	for _, cfg := range []BindingConfig{{}, {MaxDepth: 256}, {MaxFields: 1000000}, {MaxFormBytes: 1073741824}} {
		if _, e := New("/").Configure(WithConfig(cfg)); e != nil {
			t.Fatal(e)
		}
	}
	for _, cfg := range []BindingConfig{{MaxDepth: -1}, {MaxDepth: 257}, {MaxFields: -1}, {MaxFields: 1000001}, {MaxCollectionElements: -1}, {MaxCollectionElements: 1000001}, {MaxFormBytes: -1}, {MaxFormBytes: 1073741825}, {MaxQueryBytes: -1}, {MaxQueryBytes: 1073741825}} {
		if _, e := New("/").Configure(WithConfig(cfg)); !errors.Is(e, ErrInvalidConfiguration) {
			t.Fatal(cfg, e)
		}
	}
}

type bindingText string

func (b *bindingText) UnmarshalText(v []byte) error {
	switch string(v) {
	case "bad":
		return ErrConversion
	case "panic":
		panic("private")
	case "abort":
		return http.ErrAbortHandler
	case "panic-abort":
		panic(http.ErrAbortHandler)
	case "wrapped-abort":
		return fmt.Errorf("wrapped: %w", http.ErrAbortHandler)
	}
	*b = bindingText(v)
	return nil
}
func TestBindingTypedRoutesAndText(t *testing.T) {
	type nested struct {
		ID   int
		Name string
	}
	type model struct {
		Name     string
		Count    int
		Child    nested
		Values   map[string]nested
		Float    float64
		Text     bindingText
		Nullable *int
	}
	c := bindingContext("")
	c.rawQuery = ""
	c.Params = map[string]string{"Name": "0007"}
	c.RouteValues = Dictionary{"Name": 7, "Count": 8, "Child": nested{ID: 99, Name: "new"}, "Values": map[string]nested{"a": {ID: 99, Name: "map"}}, "Text": "ok", "Nullable": nil}
	m := model{Child: nested{ID: 1}, Values: map[string]nested{"a": {ID: 2}}}
	if e := BindInto(c, &m, BindingOptions{Exclude: []string{"Child.ID", "Values[].ID"}}); e != nil || m.Name != "0007" || m.Count != 8 || m.Child.ID != 1 || m.Values["a"].ID != 2 || m.Text != "ok" {
		t.Fatalf("%+v %v", m, e)
	}
	for _, raw := range []any{math.Inf(1), math.NaN()} {
		c.RouteValues = Dictionary{"Float": raw}
		if _, e := Bind[model](c); !errors.Is(e, ErrConversion) {
			t.Fatal(e)
		}
	}
	for _, v := range []string{"bad", "panic"} {
		c.RouteValues = Dictionary{"Text": v}
		_, e := Bind[model](c)
		if e == nil || strings.Contains(e.Error(), "private") {
			t.Fatal(e)
		}
	}
}

func TestBindingGuardsAndNoOverwrite(t *testing.T) {
	type model struct {
		Name   string
		Number *int
		Tags   []string
	}
	n := 4
	m := model{Name: "old", Number: &n, Tags: []string{"old", ""}}
	c := bindingContext("Name=new&Number=9&Tags=new&Tags=fill&Tags=tail")
	if e := BindInto(c, &m, BindingOptions{NoOverwrite: true}); e != nil || m.Name != "old" || *m.Number != 4 || strings.Join(m.Tags, ",") != "old,fill,tail" {
		t.Fatalf("%+v %v", m, e)
	}
	if e := BindInto[model](c, nil); !errors.Is(e, ErrInvalidBinding) {
		t.Fatal(e)
	}
	if _, e := Bind[model](c, BindingOptions{}, BindingOptions{}); !errors.Is(e, ErrInvalidBinding) {
		t.Fatal(e)
	}
	for _, path := range []string{"", "Missing", "Name.Nope", "Number[]", "Tags[].Missing"} {
		if _, e := Bind[model](c, BindingOptions{Exclude: []string{path}}); !errors.Is(e, ErrInvalidBinding) {
			t.Fatal(path, e)
		}
	}
	if _, e := Bind[int](c); !errors.Is(e, ErrUnsupportedBinding) {
		t.Fatal(e)
	}
	c = bindingContext("")
	c.rawQuery = ""
	c.RouteValues = Dictionary{"Number": nil}
	if e := BindInto(c, &m); e != nil || m.Number != nil {
		t.Fatal(e)
	}
	c.RouteValues = Dictionary{"Name": nil}
	if _, e := Bind[model](c); !errors.Is(e, ErrNullValue) {
		t.Fatal(e)
	}
	if _, e := Bind[model](c, BindingOptions{IgnoreErrors: true}); e != nil {
		t.Fatal(e)
	}
	c.RouteValues = Dictionary{"Number": 7}
	if e := BindInto(c, &m); e != nil || *m.Number != 7 {
		t.Fatal(e)
	}
}
func TestBindingTypedContainers(t *testing.T) {
	type item struct{ Name string }
	type model struct {
		Children []item
		Mapping  map[string]item
	}
	c := bindingContext("")
	c.rawQuery = ""
	c.RouteValues = Dictionary{"Children": []item{{Name: "one"}, {Name: "two"}}, "Mapping": map[string]item{"x": {Name: "map"}}}
	v, e := Bind[model](c)
	if e != nil || len(v.Children) != 2 || v.Mapping["x"].Name != "map" {
		t.Fatalf("%+v %v", v, e)
	}
	c.RouteValues = Dictionary{"Children": []item{}}
	if _, e := Bind[model](c); e != nil {
		t.Fatal(e)
	}
	var ptr *string
	c.RouteValues = Dictionary{"Unknown": ptr}
	if _, e := Bind[model](c); e != nil {
		t.Fatal(e)
	}
}

func TestBindingWholePresenceAndProtectedShapes(t *testing.T) {
	type item struct {
		ID   int
		Name string
	}
	type guarded struct {
		ID   int `bind:"-"`
		Name string
	}
	type model struct {
		Child    *item
		Items    []*item
		Map      map[string]*item
		Ordinary []string
		Tagged   []guarded
		Value    item
	}
	child := &item{ID: 3, Name: "old"}
	tail := &item{ID: 4, Name: "tail"}
	oldMap := map[string]*item{"keep": child}
	m := model{Child: child, Items: []*item{child, tail}, Map: oldMap, Ordinary: []string{"old"}, Tagged: []guarded{{ID: 6, Name: "old"}}, Value: item{ID: 7, Name: "old"}}
	c := bindingContext("")
	c.rawQuery = ""
	c.Params = nil
	c.RouteValues = Dictionary{"Child": (*item)(nil), "Items": []*item{}, "Map": map[string]*item{}, "Ordinary": []string{}, "Tagged": []guarded{}, "Value": item{}}
	opts := BindingOptions{Exclude: []string{"Child.ID", "Items[].ID", "Map[].ID", "Value.ID"}}
	if e := BindInto(c, &m, opts); e != nil {
		t.Fatal(e)
	}
	if m.Child != child || len(m.Items) != 2 || m.Items[1] != tail || m.Map["keep"] != child || len(m.Ordinary) != 0 || len(m.Tagged) != 1 || m.Tagged[0].ID != 6 || m.Value.ID != 7 || m.Value.Name != "" {
		t.Fatalf("%+v", m)
	}
	c.RouteValues = Dictionary{"Items": []*item{{ID: 99, Name: "new"}}, "Map": map[string]*item{"keep": {ID: 99, Name: "new"}}, "Tagged": []guarded{{ID: 99, Name: "new"}}}
	if e := BindInto(c, &m, opts); e != nil {
		t.Fatal(e)
	}
	if m.Items[0].ID != 3 || m.Items[0].Name != "new" || m.Items[1] != tail || m.Map["keep"].ID != 3 || m.Tagged[0].ID != 6 || m.Tagged[0].Name != "new" || child.Name != "old" || oldMap["keep"] != child {
		t.Fatalf("%+v", m)
	}
	c.RouteValues = Dictionary{"Items": []*item(nil), "Map": map[string]*item(nil), "Tagged": []guarded(nil)}
	if e := BindInto(c, &m, opts); e != nil || len(m.Items) != 2 || len(m.Map) != 1 || len(m.Tagged) != 1 {
		t.Fatalf("%+v %v", m, e)
	}
	plain := struct {
		Items []item
		Map   map[string]item
		Child *item
	}{[]item{{ID: 1}}, map[string]item{"a": {ID: 1}}, child}
	c.RouteValues = Dictionary{"Items": []item{}, "Map": map[string]item{}, "Child": (*item)(nil)}
	if e := BindInto(c, &plain); e != nil || plain.Items == nil || len(plain.Items) != 0 || plain.Map == nil || len(plain.Map) != 0 || plain.Child != nil {
		t.Fatalf("%+v %v", plain, e)
	}
	c.RouteValues = Dictionary{"Items": []item(nil), "Map": map[string]item(nil)}
	if e := BindInto(c, &plain); e != nil || plain.Items != nil || plain.Map != nil {
		t.Fatal(plain, e)
	}
}

func TestBindingExactCapsAndSchema(t *testing.T) {
	type model struct {
		A      string
		B      string
		List   []string
		Map    map[string]string
		Nested *struct{ Name string }
	}
	for _, tc := range []struct {
		cfg  BindingConfig
		raw  string
		fail bool
	}{{BindingConfig{MaxFormBytes: 3}, "A=x", false}, {BindingConfig{MaxFormBytes: 2}, "A=x", true}, {BindingConfig{MaxFields: 1}, "A=x", false}, {BindingConfig{MaxFields: 1}, "A=x&B=y", true}, {BindingConfig{MaxCollectionElements: 2}, "List=a&List=b", false}, {BindingConfig{MaxCollectionElements: 1}, "List=a&List=b", true}, {BindingConfig{MaxDepth: 1}, "Nested.Name=x", true}, {BindingConfig{MaxDepth: 2}, "Nested.Name=x", false}, {BindingConfig{MaxCollectionElements: 1}, "Map.a=x&Map.b=y", true}} {
		c := bindingContext(tc.raw)
		c.rawQuery = ""
		c.Params = nil
		c.RouteValues = nil
		c.configuration, _ = New("/").Configure(WithConfig(tc.cfg))
		_, e := Bind[model](c)
		if tc.fail != errors.Is(e, ErrBindingLimit) {
			t.Errorf("%+v: %v", tc, e)
		}
	}
	c := bindingContext("A=one&a=two")
	if _, e := Bind[model](c); !errors.Is(e, ErrInvalidBinding) {
		t.Fatal(e)
	}
	type collision struct {
		A string `bind:"same"`
		B string `bind:"SAME"`
	}
	if _, e := Bind[collision](c); !errors.Is(e, ErrInvalidBinding) {
		t.Fatal(e)
	}
	c = bindingContext("Nested.Unknown=x")
	if _, e := Bind[model](c); e != nil {
		t.Fatal(e)
	}
}

func TestBindingRootGuardsAndTypedAliases(t *testing.T) {
	type item struct {
		ID   int
		Name string `bind:"wire"`
	}
	c := bindingContext("")
	c.rawQuery = ""
	c.Params = nil
	c.RouteValues = Dictionary{"0": item{ID: 99, Name: "new"}}
	items := []item{{ID: 7, Name: "old"}, {ID: 8, Name: "tail"}}
	if e := BindInto(c, &items, BindingOptions{Exclude: []string{"[].ID"}}); e != nil || items[0].ID != 7 || items[0].Name != "new" || len(items) != 2 {
		t.Fatal(items, e)
	}
	type model struct{ Value item }
	c.RouteValues = Dictionary{"Value": map[string]any{"ID": 99, "wire": "new"}}
	m := model{Value: item{ID: 7}}
	if e := BindInto(c, &m, BindingOptions{Exclude: []string{"Value.ID"}}); e != nil || m.Value.ID != 7 || m.Value.Name != "new" {
		t.Fatal(m, e)
	}
}

type bindingCancelReader struct {
	cancel context.CancelFunc
	done   bool
}

func (b *bindingCancelReader) Read(p []byte) (int, error) {
	if b.done {
		return 0, io.EOF
	}
	b.done = true
	b.cancel()
	return copy(p, "Name=changed"), nil
}
func (b *bindingCancelReader) Close() error { return nil }
func TestBindingCancellationAbortAndSafeErrors(t *testing.T) {
	type model struct {
		Name string
		Text bindingText
	}
	for _, value := range []string{"abort", "panic-abort"} {
		c := bindingContext("Text=" + value)
		func() {
			defer func() {
				if v := recover(); v != http.ErrAbortHandler {
					t.Errorf("abort %s: %v", value, v)
				}
			}()
			_, _ = Bind[model](c)
			t.Error("native abort returned")
		}()
	}
	c := bindingContext("Text=wrapped-abort")
	if _, e := Bind[model](c); !errors.Is(e, http.ErrAbortHandler) {
		t.Fatal(e)
	}
	c = bindingContext("Name=changed")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.Request = c.Request.WithContext(ctx)
	body := &bindingCancelReader{cancel: cancel}
	c.Request.Body = body
	m := model{Name: "old"}
	if e := BindInto(c, &m, BindingOptions{IgnoreErrors: true}); !errors.Is(e, context.Canceled) || m.Name != "old" {
		t.Fatal(m, e)
	}
	e := &BindingError{Kind: BindingErrorInput, Fields: []BindingFieldError{{Field: "Name", Code: "conversion", Message: "rejected"}}, Cause: errors.New("private-secret")}
	raw, err := json.Marshal(e)
	if err != nil || strings.Contains(string(raw), "private-secret") || !strings.Contains(string(raw), `"kind":"input"`) || !errors.Is(e, ErrBinding) {
		t.Fatal(string(raw), err)
	}
}
func TestBindingParameterCapsAndArrays(t *testing.T) {
	type model struct {
		A    string
		List [2]int
	}
	for _, raw := range []string{"A=x&A=y&A=z", "Unknown=x&Unknown=y&Unknown=z"} {
		c := bindingContext(raw)
		c.configuration, _ = New("/").Configure(WithConfig(RequestConfig{ParameterLimit: 2}))
		if _, e := Bind[model](c); !errors.Is(e, ErrBindingLimit) {
			t.Fatal(e)
		}
	}
	c := bindingContext("List[9]=1&List_22=2")
	c.rawQuery = ""
	v, e := Bind[model](c)
	if e != nil || v.List != [2]int{1, 2} {
		t.Fatal(v, e)
	}
	c = bindingContext("List[1]=1&List[2]=2&List[3]=3")
	if _, e := Bind[model](c); !errors.Is(e, ErrInvalidBinding) {
		t.Fatal(e)
	}
	c = bindingContext("A=x")
	body := &bindingCountingBody{reader: strings.NewReader("A=x")}
	c.Request.Body = body
	if _, e := c.Query(); e != nil || body.reads != 0 {
		t.Fatal(e, body.reads)
	}
}

func TestBindingMalformedPathBoundaries(t *testing.T) {
	for _, key := range []string{"", ".A", "A.", "A..B", "A[", "A]", "A[]", "A[0]bad", "A[0].", "A[-1]", "[0]", string([]byte{255}), strings.Repeat("a", 4097)} {
		if _, e := bindingParts(key); e == nil {
			t.Errorf("accepted malformed path %q", key)
		}
	}
	for _, key := range []string{"A", "A.B", "A[0]", "A[0].B"} {
		if _, e := bindingParts(key); e != nil {
			t.Fatal(key, e)
		}
	}
}

func TestBindingTypedAliasSourcePrecedence(t *testing.T) {
	type item struct {
		Name string `bind:"wire"`
	}
	type model struct{ Child item }
	c := bindingContext("Child.wire=form")
	c.rawQuery = "Child.wire=query"
	c.Params = nil
	c.RouteValues = Dictionary{"Child": map[string]string{"wire": "route"}}
	v, e := Bind[model](c)
	if e != nil || v.Child.Name != "form" {
		t.Fatal(v, e)
	}
	c = bindingContext("")
	c.rawQuery = "Child.wire=query"
	c.Params = nil
	c.RouteValues = Dictionary{"Child": map[string]string{"wire": "route"}}
	c.configuration, _ = New("/").Configure(WithConfig(BindingConfig{MaxFields: 1}))
	v, e = Bind[model](c)
	if e != nil || v.Child.Name != "query" {
		t.Fatal(v, e)
	}
}

func TestBindingTypedCycleBound(t *testing.T) {
	var cycle any
	cycle = &cycle
	c := bindingContext("")
	c.rawQuery = ""
	c.Params = nil
	c.RouteValues = Dictionary{"Name": cycle}
	type model struct{ Name string }
	if _, e := Bind[model](c); !errors.Is(e, ErrBindingLimit) {
		t.Fatal(e)
	}
}

func TestBindingOpaqueTypedScalar(t *testing.T) {
	type model struct{ When time.Time }
	original := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	c := bindingContext("")
	c.rawQuery = ""
	c.Params = nil
	c.RouteValues = Dictionary{"When": original}
	v, e := Bind[model](c)
	if e != nil || !v.When.Equal(original) {
		t.Fatal(v, e)
	}
	c.RouteValues = Dictionary{"When": "2021-02-03T04:05:06Z"}
	v, e = Bind[model](c)
	if e != nil || v.When.Year() != 2021 {
		t.Fatal(v, e)
	}
}

func TestBindingStructuredAliasContainerMerge(t *testing.T) {
	type nested struct{ A, B string }
	type child struct {
		Nested nested `bind:"wire"`
		Zed    string `bind:"A"`
	}
	type model struct{ Child child }
	c := bindingContext("")
	c.Params = nil
	c.rawQuery = "Child.wire.A=query&Child.A=query"
	c.RouteValues = Dictionary{"Child": map[string]any{"wire": map[string]string{"A": "route", "B": "keep"}, "A": "route"}}
	v, e := Bind[model](c)
	if e != nil || v.Child.Nested.A != "query" || v.Child.Nested.B != "keep" || v.Child.Zed != "query" {
		t.Fatal(v, e)
	}
	c.rawQuery = ""
	c.RouteValues = Dictionary{"Child": map[string]string{"Zed": "one", "A": "two"}}
	if _, e := Bind[model](c); !errors.Is(e, ErrInvalidBinding) {
		t.Fatal(e)
	}
}
func TestBindingErrorGolden(t *testing.T) {
	e := BindingError{Kind: BindingErrorInput, Fields: []BindingFieldError{{Field: "Name", Code: "conversion", Message: "binding field rejected"}}, Cause: errors.New("private")}
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	golden, err := os.ReadFile("testdata/binding-error.golden.json")
	if err != nil || strings.TrimSpace(string(golden)) != string(raw) {
		t.Fatal(string(raw), err)
	}
}

func TestBindingExactTypedDecimalAndRawSpelling(t *testing.T) {
	type model struct {
		Price Decimal
		Raw   string
	}
	d, ok := parseDecimal("1.20")
	if !ok {
		t.Fatal("fixture")
	}
	c := bindingContext("")
	c.rawQuery = ""
	c.Params = map[string]string{"Price": "001.20", "Raw": "001.20"}
	c.RouteValues = Dictionary{"Price": d, "Raw": d}
	v, e := Bind[model](c)
	if e != nil || v.Price.String() != d.String() || v.Raw != "001.20" {
		t.Fatal(v, e)
	}
}

func TestBindingSourceBoundariesAndMapAtomicity(t *testing.T) {
	type model struct {
		Name string
		Flag bool
		Map  map[string]*struct{ Name string }
		Z    int
	}
	for _, charset := range []string{"utf8", "UTF-8", "utf-8"} {
		c := bindingContext("Name=form")
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset="+charset)
		c.rawQuery = "%zz"
		v, e := Bind[model](c, BindingOptions{BodyOnly: true})
		if e != nil || v.Name != "form" {
			t.Fatal(v, e)
		}
	}
	c := bindingContext("Name=form")
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=latin1")
	if _, e := Bind[model](c); !errors.Is(e, ErrUnsupportedBinding) {
		t.Fatal(e)
	}
	c = bindingContext("Flag=on&Flag=garbage")
	if _, e := Bind[model](c); !errors.Is(e, ErrConversion) {
		t.Fatal(e)
	}
	old := &struct{ Name string }{"old"}
	oldMap := map[string]*struct{ Name string }{"a": old}
	m := model{Map: oldMap, Z: 4}
	c = bindingContext("")
	c.Params = nil
	c.rawQuery = ""
	c.RouteValues = Dictionary{"Map": map[string]map[string]string{"a": {"Name": "new"}}, "Z": "bad"}
	if e := BindInto(c, &m); !errors.Is(e, ErrConversion) || m.Map["a"] != old || oldMap["a"].Name != "old" || m.Z != 4 {
		t.Fatal(m, e)
	}
}

type bindingProtectedText struct {
	ID   int `bind:"-"`
	Name string
}

func (b *bindingProtectedText) UnmarshalText(raw []byte) error {
	if string(raw) == "panic" {
		panic("converter should be skipped")
	}
	b.ID = 99
	b.Name = string(raw)
	return nil
}

type bindingExplicitText struct {
	ID   int
	Name string
}

func (b *bindingExplicitText) UnmarshalText(raw []byte) error {
	b.ID = 99
	b.Name = string(raw)
	return nil
}

type bindingCancelText string

func (b *bindingCancelText) UnmarshalText(raw []byte) error {
	cause := context.Canceled
	if strings.Contains(string(raw), "deadline") {
		cause = context.DeadlineExceeded
	}
	switch {
	case strings.HasPrefix(string(raw), "wrapped"):
		return fmt.Errorf("opaque: %w", cause)
	case strings.HasPrefix(string(raw), "joined"):
		return errors.Join(errors.New("other private cause"), cause)
	}
	return cause
}
func TestBindingConvertedStructPolicy(t *testing.T) {
	type model struct {
		Child *bindingProtectedText
		Other *bindingExplicitText
	}
	old := &bindingProtectedText{ID: 7, Name: "old"}
	other := &bindingExplicitText{ID: 8, Name: "old"}
	m := model{Child: old, Other: other}
	c := bindingContext("Child=new&Other=new")
	if e := BindInto(c, &m, BindingOptions{Exclude: []string{"Other.ID"}}); e != nil || m.Child.ID != 7 || m.Child.Name != "new" || m.Other.ID != 8 || m.Other.Name != "new" || old.Name != "old" || other.Name != "old" {
		t.Fatalf("%+v %v", m, e)
	}
	m = model{Child: &bindingProtectedText{ID: 7}, Other: &bindingExplicitText{ID: 8}}
	if e := BindInto(c, &m, BindingOptions{NoOverwrite: true, Exclude: []string{"Other.ID"}}); e != nil || m.Child.ID != 7 || m.Child.Name != "new" || m.Other.ID != 8 || m.Other.Name != "new" {
		t.Fatalf("recursive NoOverwrite %+v %v", m, e)
	}
	c = bindingContext("Child=panic")
	if e := BindInto(c, &m, BindingOptions{Exclude: []string{"Child"}}); e != nil {
		t.Fatal(e)
	}
}
func TestBindingZeroLengthPhysicalBody(t *testing.T) {
	type model struct{ Name string }
	for _, bodyOnly := range []bool{false, true} {
		c := bindingContext("")
		body := &bindingCountingBody{reader: strings.NewReader("Name=stream")}
		c.Request.Body = body
		c.Request.ContentLength = 0
		v, e := Bind[model](c, BindingOptions{BodyOnly: bodyOnly})
		if e != nil || v.Name != "stream" || body.reads == 0 {
			t.Fatalf("bodyOnly %v: %+v %v reads%d", bodyOnly, v, e, body.reads)
		}
	}
}
func TestBindingPointerRootNancySuffix(t *testing.T) {
	type item struct{ Name string }
	for _, raw := range []string{"Name[9]=one&Name[88]=two", "Name_9=one&Name_88=two"} {
		c := bindingContext(raw)
		c.rawQuery = ""
		c.Params = nil
		c.RouteValues = nil
		v, e := Bind[*[]item](c)
		if e != nil || v == nil || len(*v) != 2 || (*v)[1].Name != "two" {
			t.Fatalf("%s: %+v %v", raw, v, e)
		}
		var target *[]item
		c = bindingContext(raw)
		c.rawQuery = ""
		c.Params = nil
		c.RouteValues = nil
		if e := BindInto(c, &target); e != nil || target == nil || len(*target) != 2 || (*target)[0].Name != "one" {
			t.Fatalf("%s: %+v %v", raw, target, e)
		}
	}
}
func TestBindingConverterCancellationNeverIgnored(t *testing.T) {
	type model struct {
		A string
		Z bindingCancelText
	}
	for _, raw := range []string{"cancel", "wrapped-cancel", "joined-cancel", "deadline", "wrapped-deadline", "joined-deadline"} {
		c := bindingContext("A=new&Z=" + raw)
		m := model{A: "old", Z: "old"}
		e := BindInto(c, &m, BindingOptions{IgnoreErrors: true})
		cause := context.Canceled
		if strings.Contains(raw, "deadline") {
			cause = context.DeadlineExceeded
		}
		var failure *BindingError
		if !errors.Is(e, cause) || !errors.As(e, &failure) || failure.Kind != BindingErrorCanceled || m.A != "old" || m.Z != "old" || c.Request.Context().Err() != nil {
			t.Fatalf("%s: %+v %v", raw, m, e)
		}
	}
}

type bindingMapText map[string]bindingExplicitText

func (b *bindingMapText) UnmarshalText(raw []byte) error {
	*b = bindingMapText{"a": {ID: 99, Name: string(raw)}}
	return nil
}
func TestBindingConvertedMapPolicy(t *testing.T) {
	type model struct{ Map bindingMapText }
	old := bindingMapText{"a": {ID: 7, Name: "old"}, "tail": {ID: 8, Name: "tail"}}
	m := model{Map: old}
	c := bindingContext("Map=new")
	if e := BindInto(c, &m, BindingOptions{Exclude: []string{"Map[].ID"}}); e != nil || m.Map["a"].ID != 7 || m.Map["a"].Name != "new" || m.Map["tail"].ID != 8 || old["a"].Name != "old" {
		t.Fatal(m, e)
	}
	m = model{Map: bindingMapText{"a": {ID: 7}}}
	if e := BindInto(c, &m, BindingOptions{NoOverwrite: true}); e != nil || m.Map["a"].ID != 7 || m.Map["a"].Name != "new" {
		t.Fatal(m, e)
	}
}
