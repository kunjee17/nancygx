package nancygx_test

import (
	"errors"
	n "github.com/kunjee17/nancygx"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestValuesDistinguishPresenceAndMultiplicity(t *testing.T) {
	d := n.Dictionary{"null": nil, "empty": ""}
	if d.Lookup("absent").Exists() || !d.Lookup("null").IsNull() {
		t.Fatal("presence")
	}
	if v, e := n.Convert[string](d.Lookup("empty")); e != nil || v != "" {
		t.Fatal(v, e)
	}
	if _, e := n.Convert[int](d.Lookup("absent")); !errors.Is(e, n.ErrMissingValue) {
		t.Fatal(e)
	}
	if _, e := n.Convert[int](d.Lookup("null")); !errors.Is(e, n.ErrNullValue) {
		t.Fatal(e)
	}
	if v, e := n.Convert[[]int](n.ValueOf([]string{"1", "2"})); e != nil || !reflect.DeepEqual(v, []int{1, 2}) {
		t.Fatal(v, e)
	}
	if _, e := n.Convert[int](n.ValueOf([]string{"1", "2"})); !errors.Is(e, n.ErrMultipleValues) {
		t.Fatal(e)
	}
	if v, e := n.Convert[int](n.ValueOf([]string{"3"})); e != nil || v != 3 {
		t.Fatal(v, e)
	}
	if v, e := n.Convert[[]int](n.ValueOf([]string{})); e != nil || len(v) != 0 {
		t.Fatal(v, e)
	}
}
func TestValueConversionsRejectInvalidAndOverflow(t *testing.T) {
	type label string
	type number int8
	if v, e := n.Convert[label](n.ValueOf("हैलो")); e != nil || v != "हैलो" {
		t.Fatal(v, e)
	}
	if v, e := n.Convert[number](n.ValueOf("127")); e != nil || v != 127 {
		t.Fatal(v, e)
	}
	for _, raw := range []any{"128", "secret-token", struct{}{}, math.Inf(1), 1.5, []string{}} {
		if _, e := n.Convert[int8](n.ValueOf(raw)); !errors.Is(e, n.ErrConversion) || strings.Contains(e.Error(), "secret-token") {
			t.Fatal(raw, e)
		}
	}
	for _, raw := range []any{"NaN", "Inf", math.NaN()} {
		if _, e := n.Convert[float64](n.ValueOf(raw)); !errors.Is(e, n.ErrConversion) {
			t.Fatal(e)
		}
	}
}

func TestPrimitiveConversionBoundaries(t *testing.T) {
	if v, e := n.Convert[uint64](n.ValueOf("18446744073709551615")); e != nil || v != ^uint64(0) {
		t.Fatal(v, e)
	}
	if _, e := n.Convert[uint8](n.ValueOf(-1)); !errors.Is(e, n.ErrConversion) {
		t.Fatal(e)
	}
	if v, e := n.Convert[bool](n.ValueOf(true)); e != nil || !v {
		t.Fatal(v, e)
	}
	if v, e := n.Convert[float32](n.ValueOf(uint16(42))); e != nil || v != 42 {
		t.Fatal(v, e)
	}
	if v, e := n.Convert[string](n.ValueOf(float32(1.5))); e != nil || v != "1.5" {
		t.Fatal(v, e)
	}
	if _, e := n.Convert[struct{}](n.ValueOf("x")); !errors.Is(e, n.ErrConversion) {
		t.Fatal(e)
	}
	if _, e := n.Convert[[]struct{}](n.ValueOf([]string{})); !errors.Is(e, n.ErrConversion) {
		t.Fatal(e)
	}
	if v, e := n.Convert[[]bool](n.ValueOf("true")); e != nil || len(v) != 1 || !v[0] {
		t.Fatal(v, e)
	}
	if _, e := n.Convert[[]int](n.ValueOf([]string{"bad"})); !errors.Is(e, n.ErrConversion) {
		t.Fatal(e)
	}
	d := n.Dictionary{"x": 1}
	if !d.Lookup("x").Exists() || d.Lookup("x").Raw() != 1 || d.Lookup("x").IsNull() {
		t.Fatal("raw")
	}
}

func TestConversionsRejectUnsupportedSourceShapes(t *testing.T) {
	for _, raw := range []any{[]struct{}{}, []map[string]string{}, []*int{}, [][]string{}, [][]string{{"1"}}, []any{}, []any{"1"}} {
		if _, err := n.Convert[[]int](n.ValueOf(raw)); !errors.Is(err, n.ErrConversion) {
			t.Errorf("source %T: want ErrConversion, got %v", raw, err)
		}
		if _, err := n.Convert[int](n.ValueOf(raw)); !errors.Is(err, n.ErrConversion) {
			t.Errorf("scalar source %T: want ErrConversion, got %v", raw, err)
		}
	}
	type digit string
	type digits []digit
	for _, raw := range []any{[]string{}, []digit{}, digits{}} {
		v, err := n.Convert[[]int](n.ValueOf(raw))
		if err != nil || len(v) != 0 {
			t.Fatalf("primitive source %T: %v %v", raw, v, err)
		}
	}
	if v, err := n.Convert[[]int](n.ValueOf(digits{"1", "2"})); err != nil || !reflect.DeepEqual(v, []int{1, 2}) {
		t.Fatal(v, err)
	}
}
