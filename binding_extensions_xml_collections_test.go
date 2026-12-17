package nancygx

import (
	"context"
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func checkXMLCollectionConverter[T any](t *testing.T, result T) {
	t.Helper()
	type model struct {
		Values T `xml:"Value"`
	}
	for _, text := range []string{"bad", "1"} {
		t.Run(text, func(t *testing.T) {
			calls := 0
			raw := false
			app, e := New("/").ConfigureBinding(WithBindingConverter[T]("collection", func(_ context.Context, in BindingValueInput) (T, error) {
				calls++
				values, ok := in.Value.([]any)
				raw = ok && len(values) == 1 && values[0] == text
				return result, nil
			}))
			if e != nil {
				t.Fatal(e)
			}
			c := newContext(httptest.NewRequest("POST", "/", strings.NewReader("<model><Value>"+text+"</Value></model>")), Route{}, nil)
			c.Request.Header.Set("Content-Type", "application/xml")
			c.scope = &requestScope{}
			c.configuration = app
			got, e := Bind[model](c)
			if e != nil || calls != 1 || !raw || !reflect.DeepEqual(got.Values, result) {
				t.Fatalf("result=%#v calls=%d raw=%t err=%v", got.Values, calls, raw, e)
			}
			if _, e = Bind[model](c, BindingOptions{Exclude: []string{"Values"}}); e != nil || calls != 1 {
				t.Fatalf("excluded converter calls=%d err=%v", calls, e)
			}
		})
	}
}
func TestExtensionXMLCollectionRawConverterSelection(t *testing.T) {
	t.Run("slice", func(t *testing.T) { checkXMLCollectionConverter(t, []int{4, 5}) })
	t.Run("array", func(t *testing.T) { checkXMLCollectionConverter(t, [2]int{4, 5}) })
	t.Run("pointer-slice", func(t *testing.T) { v := []int{4, 5}; checkXMLCollectionConverter(t, &v) })
	t.Run("pointer-array", func(t *testing.T) { v := [2]int{4, 5}; checkXMLCollectionConverter(t, &v) })
}
func TestExtensionXMLCollectionConverterPointerPriority(t *testing.T) {
	type model struct {
		Values *[]int `xml:"Value"`
	}
	exact, pointee := 0, 0
	value := []int{4}
	app, e := New("/").ConfigureBinding(WithBindingConverter[[]int]("slice", func(context.Context, BindingValueInput) ([]int, error) { pointee++; return []int{9}, nil }), WithBindingConverter[*[]int]("pointer", func(_ context.Context, in BindingValueInput) (*[]int, error) {
		exact++
		values, ok := in.Value.([]any)
		if !ok || len(values) != 1 || values[0] != "bad" {
			t.Errorf("raw pointer input: %#v", in.Value)
		}
		return &value, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	c := newContext(httptest.NewRequest("POST", "/", strings.NewReader("<model><Value>bad</Value></model>")), Route{}, nil)
	c.Request.Header.Set("Content-Type", "application/xml")
	c.scope = &requestScope{}
	c.configuration = app
	got, e := Bind[model](c)
	if e != nil || got.Values == nil || (*got.Values)[0] != 4 || exact != 1 || pointee != 0 {
		t.Fatalf("%+v exact=%d pointee=%d %v", got, exact, pointee, e)
	}
}
func TestExtensionXMLCollectionConverterGuardedOldAliases(t *testing.T) {
	type item struct {
		ID   int
		Name string
	}
	type model struct {
		Values []*item `xml:"Value"`
	}
	calls := 0
	app, e := New("/").ConfigureBinding(WithBindingConverter[[]*item]("items", func(_ context.Context, in BindingValueInput) ([]*item, error) {
		calls++
		values, ok := in.Value.([]any)
		if !ok || len(values) != 1 {
			t.Errorf("raw collection: %#v", in.Value)
		} else {
			d, ok := values[0].(Dictionary)
			if !ok || d["ID"] != "bad" {
				t.Errorf("raw struct element: %#v", values[0])
			}
		}
		return []*item{{ID: 99, Name: "fill"}}, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	c := newContext(httptest.NewRequest("POST", "/", strings.NewReader("<model><Value><ID>bad</ID><Name>wire</Name></Value></model>")), Route{}, nil)
	c.Request.Header.Set("Content-Type", "application/xml")
	c.scope = &requestScope{}
	c.configuration = app
	old := &item{ID: 7}
	oldSlice := []*item{old, {ID: 8, Name: "tail"}}
	got := model{Values: oldSlice}
	if e = BindInto(c, &got, BindingOptions{NoOverwrite: true, Exclude: []string{"Values[].ID"}}); e != nil || len(got.Values) != 2 || got.Values[0].ID != 7 || got.Values[0].Name != "fill" || got.Values[1].Name != "tail" || old.Name != "" || oldSlice[0] != old || calls != 1 {
		t.Fatalf("%+v old=%+v calls=%d %v", got.Values, old, calls, e)
	}
}

func TestExtensionXMLCollectionConverterOverlayMemo(t *testing.T) {
	type model struct {
		Values  []int `xml:"Value"`
		Sibling []int `xml:"Sibling"`
	}
	counts := map[string]int{}
	app, e := New("/").ConfigureBinding(WithBindingConverter[[]int]("ints", func(_ context.Context, in BindingValueInput) ([]int, error) {
		counts[in.Field]++
		raw, ok := in.Value.([]any)
		if !ok || len(raw) != 1 {
			t.Errorf("collection shape: %#v", in.Value)
		} else if _, ok = raw[0].(string); !ok {
			t.Errorf("raw string: %T", raw[0])
		}
		return []int{counts[in.Field]}, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	c := newContext(httptest.NewRequest("POST", "/?Values=override", strings.NewReader("<model><Value>bad</Value><Sibling>1</Sibling></model>")), Route{}, nil)
	c.Request.Header.Set("Content-Type", "application/xml")
	c.scope = &requestScope{}
	c.configuration = app
	got, e := Bind[model](c)
	if e != nil || counts["Values"] != 2 || counts["Sibling"] != 1 || got.Values[0] != 2 || got.Sibling[0] != 1 {
		t.Fatalf("%+v counts=%v %v", got, counts, e)
	}
}
func TestExtensionXMLCollectionConverterPointeeNullAndCaps(t *testing.T) {
	type model struct {
		Values *[]int `xml:"Value"`
	}
	calls := 0
	app, e := New("/").ConfigureBinding(WithBindingConverter[[]int]("ints", func(_ context.Context, in BindingValueInput) ([]int, error) {
		calls++
		values, ok := in.Value.([]any)
		if !ok || len(values) != 1 || values[0] != "bad" {
			t.Errorf("raw pointee: %#v", in.Value)
		}
		return []int{99, 5}, nil
	}))
	if e != nil {
		t.Fatal(e)
	}
	newContextFor := func() *Context {
		c := newContext(httptest.NewRequest("POST", "/", strings.NewReader("<model><Value>bad</Value></model>")), Route{}, nil)
		c.Request.Header.Set("Content-Type", "application/xml")
		c.scope = &requestScope{}
		c.configuration = app
		return c
	}
	old := []int{7, 0, 9}
	got := model{Values: &old}
	if e = BindInto(newContextFor(), &got, BindingOptions{NoOverwrite: true}); e != nil || !reflect.DeepEqual(*got.Values, []int{7, 5, 9}) || !reflect.DeepEqual(old, []int{7, 0, 9}) || calls != 1 {
		t.Fatalf("%+v old=%v calls=%d %v", got, old, calls, e)
	}
	app, e = app.ConfigureBinding(WithBindingConverter[*[]int]("ptr", func(context.Context, BindingValueInput) (*[]int, error) { return nil, nil }))
	if e != nil {
		t.Fatal(e)
	}
	if e = BindInto(newContextFor(), &got); e != nil || got.Values != nil {
		t.Fatalf("null typed result: %+v %v", got, e)
	}
	limited, e := app.Configure(WithConfig(BindingConfig{MaxCollectionElements: 1}))
	if e != nil {
		t.Fatal(e)
	}
	c := newContextFor()
	c.configuration = limited
	if _, e = Bind[model](c); !errors.Is(e, ErrBindingLimit) {
		t.Fatalf("input cap: %v", e)
	}
}
func TestExtensionXMLArrayConverterNoOverwrite(t *testing.T) {
	type model struct {
		Values [2]int `xml:"Value"`
	}
	app, e := New("/").ConfigureBinding(WithBindingConverter[[2]int]("array", func(context.Context, BindingValueInput) ([2]int, error) { return [2]int{99, 5}, nil }))
	if e != nil {
		t.Fatal(e)
	}
	c := newContext(httptest.NewRequest("POST", "/", strings.NewReader("<model><Value>bad</Value></model>")), Route{}, nil)
	c.Request.Header.Set("Content-Type", "application/xml")
	c.scope = &requestScope{}
	c.configuration = app
	got := model{Values: [2]int{7, 0}}
	if e = BindInto(c, &got, BindingOptions{NoOverwrite: true}); e != nil || got.Values != [2]int{7, 5} {
		t.Fatalf("%+v %v", got, e)
	}
}
