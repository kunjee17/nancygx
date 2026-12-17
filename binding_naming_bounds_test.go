package nancygx

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestBindingNamingRejectsOriginalBoundsBeforeCallback(t *testing.T) {
	type item struct{ Name string }
	type model struct {
		Items []item
		Child item
	}
	for _, key := range []string{"unknown.a.b", "Items[3].unknown", "Items_3.unknown", "alias[3].unknown"} {
		t.Run(key, func(t *testing.T) {
			calls := 0
			app, e := New("/").ConfigureBinding(WithFieldNameConverter("names", func(context.Context, string) (string, error) { calls++; return "Name", nil }))
			if e != nil {
				t.Fatal(e)
			}
			c := bindingContext("")
			c.configuration = app
			depth := 2
			if strings.HasPrefix(key, "Items") {
				depth = 4
			}
			_, e = bindingNaming(c, reflect.TypeFor[model](), Dictionary{key: "x"}, BindingConfig{MaxDepth: depth, MaxCollectionElements: 3})
			if e == nil || calls != 0 {
				t.Fatalf("%s: err=%v calls=%d", key, e, calls)
			}
		})
	}
}
func TestBindingNamingRequiresOneIdentifierSegment(t *testing.T) {
	for _, name := range []string{"Child.Name", "Items[0]", "Child/Name", "Child\\Name", "", strings.Repeat(" ", 2)} {
		app, e := New("/").ConfigureBinding(WithFieldNameConverter("names", func(context.Context, string) (string, error) { return name, nil }))
		if e != nil {
			t.Fatal(e)
		}
		c := bindingContext("")
		c.configuration = app
		_, e = bindingNaming(c, reflect.TypeFor[struct {
			Child struct{ Name string }
			Items []string
		}](), Dictionary{"unknown": "x"}, DefaultBindingConfig())
		if e == nil {
			t.Fatalf("accepted transformed segment %q", name)
		}
	}
}
