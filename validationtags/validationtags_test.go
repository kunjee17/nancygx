package validationtags_test

import (
	"context"
	"errors"
	"fmt"
	validator "github.com/go-playground/validator/v10"
	n "github.com/kunjee17/nancygx"
	tags "github.com/kunjee17/nancygx/validationtags"
	"strings"
	"sync"
	"testing"
)

type child struct {
	Name string `validate:"required,min=2,max=5"`
}
type customer struct {
	Name       string           `validate:"required,min=2,max=5"`
	Score      int              `validate:"gte=0,lte=10"`
	Children   []child          `validate:"dive"`
	Attributes map[string]child `validate:"dive"`
	Upload     n.UploadedFile
}

func TestTagsRulesNestedMapPrivacyAndConcurrency(t *testing.T) {
	v, e := tags.New[customer]()
	if e != nil {
		t.Fatal(e)
	}
	m := customer{Score: 11, Children: []child{{}}, Attributes: map[string]child{"SECRET]with.dots": {}}}
	r, e := n.ValidateWith(context.Background(), m, v)
	if e != nil || len(r.Errors) != 4 {
		t.Fatal(r, e)
	}
	paths := map[string]bool{}
	for _, issue := range r.Errors {
		paths[issue.Field] = true
		if strings.Contains(fmt.Sprint(issue), "SECRET") {
			t.Fatal(issue)
		}
	}
	if !paths["Children[0].Name"] || !paths["Attributes[*].Name"] {
		t.Fatal(r)
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := n.ValidateWith(context.Background(), customer{Name: "Ada", Score: 0, Children: []child{{Name: "Bob"}}}, v)
			if e != nil || !r.IsValid() {
				t.Error(r, e)
			}
		}()
	}
	wg.Wait()
}
func TestTagsNilTypeSetupMalformedAndCustom(t *testing.T) {
	if _, e := tags.New[int](); !errors.Is(e, n.ErrInvalidConfiguration) {
		t.Fatal(e)
	}
	if _, e := tags.New[**customer](); !errors.Is(e, n.ErrInvalidConfiguration) {
		t.Fatal(e)
	}
	v, e := tags.New[*customer]()
	if e != nil {
		t.Fatal(e)
	}
	r, e := n.ValidateWith(context.Background(), (*customer)(nil), v)
	if e != nil || r.IsValid() || r.Errors[0].Code != "required" {
		t.Fatal(r, e)
	}
	for _, cfg := range []tags.Config{{MaxDepth: -1}, {MaxNodes: -1}, {Setup: func(*validator.Validate) error { panic("SECRET") }}, {Setup: func(*validator.Validate) error { return errors.New("SECRET") }}} {
		if _, e := tags.New[customer](cfg); !errors.Is(e, n.ErrInvalidConfiguration) {
			t.Fatal(e)
		}
	}
	type bad struct {
		Name string `validate:"undefinedSECRET"`
	}
	malformed, e := tags.New[bad]()
	if e != nil {
		t.Fatal(e)
	}
	if _, e := n.ValidateWith(context.Background(), bad{}, malformed); !errors.Is(e, n.ErrInvalidConfiguration) {
		t.Fatal(e)
	}
	type custom struct {
		Name string `validate:"odd"`
	}
	setupCalls := 0
	ruleCalls := 0
	cv, e := tags.New[custom](tags.Config{Setup: func(v *validator.Validate) error {
		setupCalls++
		return v.RegisterValidationCtx("odd", func(ctx context.Context, fl validator.FieldLevel) bool {
			ruleCalls++
			return len(fl.Field().String())%2 == 1
		})
	}})
	if e != nil || setupCalls != 1 || ruleCalls != 0 {
		t.Fatal(e, setupCalls, ruleCalls)
	}
	r, e = n.ValidateWith(context.Background(), custom{Name: "ab"}, cv)
	if e != nil || r.IsValid() || ruleCalls != 1 {
		t.Fatal(r, e, ruleCalls)
	}
	sv, e := tags.New[custom](tags.Config{Setup: func(v *validator.Validate) error {
		v.RegisterStructValidationCtx(func(ctx context.Context, sl validator.StructLevel) {
			sl.ReportError("SECRET", "Name", "Name", "one", "")
			sl.ReportError("SECRET", "Name", "Name", "two", "")
		}, custom{})
		return v.RegisterValidation("odd", func(validator.FieldLevel) bool { return true })
	}})
	if e != nil {
		t.Fatal(e)
	}
	r, e = n.ValidateWith(context.Background(), custom{}, sv)
	if e != nil || len(r.Grouped()["Name"]) != 2 {
		t.Fatal(r, e)
	}
}
func TestTagsGraphBoundsAndCycles(t *testing.T) {
	type node struct {
		Next *node
		Name string `validate:"required"`
	}
	v, e := tags.New[*node]()
	if e != nil {
		t.Fatal(e)
	}
	m := &node{}
	m.Next = m
	r, e := n.ValidateWith(context.Background(), m, v)
	if e != nil || r.IsValid() || r.Errors[0].Code != "structure" {
		t.Fatal(r, e)
	}
	depth, e := tags.New[*node](tags.Config{MaxDepth: 2})
	if e != nil {
		t.Fatal(e)
	}
	r, e = n.ValidateWith(context.Background(), &node{Next: &node{Next: &node{}}}, depth)
	if e != nil || r.IsValid() || r.Errors[0].Code != "structure" {
		t.Fatal(r, e)
	}
	limited, e := tags.New[customer](tags.Config{MaxNodes: 2})
	if e != nil {
		t.Fatal(e)
	}
	r, e = n.ValidateWith(context.Background(), customer{}, limited)
	if e != nil || r.IsValid() || r.Errors[0].Code != "structure" {
		t.Fatal(r, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := n.ValidateWith(ctx, customer{}, limited); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	// Private cyclic state and explicitly ignored fields never enter preflight.
	type opaque struct {
		hidden  *opaque
		Ignored *opaque `validate:"-"`
		Name    string  `validate:"required"`
	}
	ov, e := tags.New[opaque]()
	if e != nil {
		t.Fatal(e)
	}
	o := opaque{Name: "yes"}
	o.hidden = &o
	o.Ignored = &o
	if r, e := n.ValidateWith(context.Background(), o, ov); e != nil || !r.IsValid() {
		t.Fatal(r, e)
	}
}

func TestTagsOverlappingAcyclicSliceViews(t *testing.T) {
	type model struct{ Values []any }
	v, e := tags.New[model]()
	if e != nil {
		t.Fatal(e)
	}
	for _, length := range []int{0, 1} {
		t.Run(fmt.Sprint(length), func(t *testing.T) {
			s := make([]any, 2)
			s[0] = "ok"
			s[1] = s[:length]
			r, e := n.ValidateWith(context.Background(), model{Values: s}, v)
			if e != nil || !r.IsValid() {
				t.Fatalf("acyclic overlapping view rejected: %+v %v", r, e)
			}
		})
	}
}
func TestTagsActualGraphCyclesRemainInvalid(t *testing.T) {
	type model struct{ Value any }
	v, e := tags.New[model]()
	if e != nil {
		t.Fatal(e)
	}
	slice := make([]any, 1)
	slice[0] = slice
	m := map[string]any{}
	m["self"] = m
	type node struct{ Next *node }
	p := &node{}
	p.Next = p
	for _, value := range []any{slice, m, p} {
		r, e := n.ValidateWith(context.Background(), model{Value: value}, v)
		if e != nil || r.IsValid() || r.Errors[0].Code != "structure" {
			t.Fatal("cycle accepted", r, e)
		}
	}
}
