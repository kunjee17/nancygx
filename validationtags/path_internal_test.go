package validationtags

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestSafeNamespaceStructuralFallbacks(t *testing.T) {
	type leaf struct{ Name string }
	type root struct {
		Items  []leaf
		Maps   map[string]map[string][]leaf
		Hidden string `validate:"-"`
	}
	for _, tc := range []struct{ raw, want string }{{"root.Items[1].Name", "Items[1].Name"}, {"root.Maps[keySECRET][xSECRET][2].Name", "Maps[*][*][2].Name"}, {"root.Maps[x].badSECRET", ""}, {"SECRET.Items[1].Name", ""}, {"root.Items[SECRET].Name", ""}, {"root.Items[0].UnknownSECRET", ""}, {"root.Hidden", ""}, {"root.Items[123456789012345678901234].Name", ""}} {
		if got := safePath(reflect.TypeFor[root](), tc.raw); got != tc.want {
			t.Fatalf("%q -> %q want %q", tc.raw, got, tc.want)
		}
	}
	if identifier("a|b") || identifier("") || !identifier("required_1") {
		t.Fatal("unsafe code")
	}
	if _, e := New[root](Config{}, Config{}); e == nil {
		t.Fatal("extra config accepted")
	}
	if _, e := New[root](Config{MaxDepth: 257}); e == nil {
		t.Fatal("depth accepted")
	}
	if _, e := New[root](Config{MaxNodes: 1000001}); e == nil {
		t.Fatal("nodes accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w := graphWalk{ctx: ctx, config: Config{MaxDepth: 64, MaxNodes: 1000}, active: map[identity]bool{}}
	if _, e := w.visit(reflect.ValueOf(root{}), 0); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
