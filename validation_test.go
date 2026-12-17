package nancygx

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestValidationDomainCompositionAndOwnership(t *testing.T) {
	type address struct{ Name string }
	type model struct {
		Name    string
		Score   int
		Address address
	}
	child := Rules[address]().Use(Required("Name", func(m address) string { return m.Name }))
	shared := []ValidationIssue{{"Name", "custom", "custom message"}, {"", "model", "model issue"}}
	v := Rules[model]().Use(Required("Name", func(m model) string { return m.Name })).Use(Length("Name", func(m model) string { return m.Name }, 1, 5)).Use(Range("Score", func(m model) int { return m.Score }, 0, 10)).Use(Nested("Address", func(m model) address { return m.Address }, child)).Use(ValidatorFunc[model](func(context.Context, model) (ValidationResult, error) { return ValidationResult{Errors: shared}, nil }))
	r, e := ValidateWith(context.Background(), model{Score: 11}, v)
	if e != nil || len(r.Errors) != 6 {
		t.Fatalf("%+v %v", r, e)
	}
	if r.Errors[3].Field != "Address.Name" || r.Errors[5].Field != "" || len(r.Grouped()["Name"]) != 3 {
		t.Fatal(r)
	}
	r.Errors[4].Message = "changed"
	g := r.Grouped()
	g["Name"][0].Message = "changed"
	if shared[0].Message != "custom message" || r.Errors[0].Message == "changed" {
		t.Fatal("slices shared")
	}
	// Unicode rune units and inclusive zero bounds differ deliberately from CLR required.
	if r, e := ValidateWith(context.Background(), "é", Length("", func(m string) string { return m }, 1, 1)); e != nil || !r.IsValid() {
		t.Fatal(r, e)
	}
	if r, e := ValidateWith(context.Background(), 0, Range("", func(m int) int { return m }, 0, 10)); e != nil || !r.IsValid() {
		t.Fatal(r, e)
	}
	if r, e := ValidateWith(context.Background(), " ", Required("", func(m string) string { return m })); e != nil || !r.IsValid() {
		t.Fatal(r, e)
	}
	if r, e := ValidateWith(context.Background(), math.NaN(), Range("", func(m float64) float64 { return m }, 0, 10)); e != nil || r.IsValid() {
		t.Fatal(r, e)
	}
	for _, v := range []Validator[string]{Length[string]("", nil, 0, 1), Length("", func(m string) string { return m }, 2, 1), Required[string, string]("", nil), Rules[string]().Check("", "", "", nil), Rules[string]().Localize(nil)} {
		_, e := ValidateWith(context.Background(), "x", v)
		if !errors.Is(e, ErrInvalidConfiguration) {
			t.Fatal(e)
		}
	}
}
func TestValidationCallbacksFaultsAndCancellation(t *testing.T) {
	secret := errors.New("SECRET panic")
	for _, tc := range []struct {
		name  string
		f     ValidatorFunc[int]
		want  ValidationErrorKind
		cause error
	}{
		{"returned", func(context.Context, int) (ValidationResult, error) { return ValidationResult{}, secret }, ValidationErrorInfrastructure, secret},
		{"joined cancellation", func(context.Context, int) (ValidationResult, error) {
			return ValidationResult{}, errors.Join(secret, fmt.Errorf("wrapped: %w", context.Canceled))
		}, ValidationErrorCanceled, context.Canceled},
		{"panic canceled", func(context.Context, int) (ValidationResult, error) { panic(context.Canceled) }, ValidationErrorConfiguration, context.Canceled},
		{"panic secret", func(context.Context, int) (ValidationResult, error) { panic(secret) }, ValidationErrorConfiguration, secret},
		{"panic string", func(context.Context, int) (ValidationResult, error) { panic("SECRET") }, ValidationErrorConfiguration, ErrInvalidConfiguration},
		{"wrapped abort", func(context.Context, int) (ValidationResult, error) {
			return ValidationResult{}, fmt.Errorf("wrapped: %w", http.ErrAbortHandler)
		}, ValidationErrorInfrastructure, http.ErrAbortHandler},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, e := ValidateWith(context.Background(), 1, tc.f)
			var ve *ValidationError
			var ex *ExecutionError
			if !r.IsValid() || !errors.As(e, &ve) || ve.Kind != tc.want || !errors.As(e, &ex) || ex.Stage != StageValidation || !errors.Is(e, tc.cause) {
				t.Fatalf("%+v %v", ve, e)
			}
		})
	}
	for _, panics := range []bool{true, false} {
		func() {
			defer func() {
				if recover() != http.ErrAbortHandler {
					t.Error("exact abort not promoted")
				}
			}()
			ValidateWith(context.Background(), 1, ValidatorFunc[int](func(context.Context, int) (ValidationResult, error) {
				if panics {
					panic(http.ErrAbortHandler)
				}
				return ValidationResult{}, http.ErrAbortHandler
			}))
		}()
	}
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	first := ValidatorFunc[int](func(context.Context, int) (ValidationResult, error) {
		cancel()
		return ValidationResult{Errors: []ValidationIssue{{Code: "invalid"}}}, nil
	})
	second := ValidatorFunc[int](func(context.Context, int) (ValidationResult, error) { calls++; return ValidationResult{}, nil })
	if r, e := ValidateWith(ctx, 1, ComposeValidators[int](first, second)); !errors.Is(e, context.Canceled) || len(r.Errors) != 0 || calls != 0 {
		t.Fatal(r, e, calls)
	}
	for _, v := range []Validator[int]{nil, ValidatorFunc[int](nil)} {
		if _, e := ValidateWith(context.Background(), 1, v); !errors.Is(e, ErrInvalidConfiguration) {
			t.Fatal(e)
		}
	}
	if _, e := ValidateWith[int](nil, 1, second); !errors.Is(e, ErrInvalidConfiguration) {
		t.Fatal(e)
	}
	if r, e := ComposeValidators[int]().Validate(context.Background(), 1); e != nil || !r.IsValid() {
		t.Fatal(r, e)
	}
}
func TestValidationRegistrySnapshotsAndInclude(t *testing.T) {
	issue := func(code string) Validator[int] {
		return Rules[int]().Check("Value", code, code, func(context.Context, int) (bool, error) { return false, nil })
	}
	base := New("/")
	a, e := base.ConfigureValidation(WithValidator("first", issue("one")), WithValidator("second", issue("two")))
	if e != nil || len(base.validationOptions) != 0 {
		t.Fatal(e)
	}
	for _, o := range []ValidationOption{WithValidator("first", issue("x")), WithValidator("first", Rules[string]()), ReplaceValidator("absent", issue("x")), ReplaceValidator("first", Rules[string]()), WithValidator[int]("nil", nil), WithValidationLocalizer("loc", nil)} {
		if _, e := a.ConfigureValidation(o); !errors.Is(e, ErrInvalidConfiguration) {
			t.Fatal(e)
		}
	}
	replacement, e := a.ConfigureValidation(ReplaceValidator("first", issue("replaced")))
	if e != nil {
		t.Fatal(e)
	}
	c := bindingContext("")
	c.configuration = replacement
	r, e := Validate(c, 1)
	if e != nil || len(r.Errors) != 2 || r.Errors[0].Code != "replaced" || a.validationOptions[0].name != "first" {
		t.Fatal(r, e)
	}
	if _, e := Validate(c, new(int)); !errors.Is(e, ErrMissingValidator) {
		t.Fatal(e)
	}
	imported := base.Include(a)
	c.configuration = imported
	r, e = Validate(c, 0)
	if e != nil || r.Errors[0].Code != "one" {
		t.Fatal(r, e)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("duplicate Include accepted")
			}
		}()
		a.Include(a)
	}()
	c.scope.closed = true
	if _, e := Validate(c, 0); !errors.Is(e, ErrRequestScopeClosed) {
		t.Fatal(e)
	}
}
func TestValidationLocalizationAndConcurrency(t *testing.T) {
	v := Rules[int]().Check("Name", "custom", "safe default", func(context.Context, int) (bool, error) { return false, nil })
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			app, e := New("/").ConfigureValidation(WithValidator("integer", v), WithValidationLocalizer("locale", func(ctx context.Context, m ValidationMessage) (string, error) {
				if m.Field != "Name" || m.Code != "custom" {
					t.Error(m)
				}
				return fmt.Sprint(i), nil
			}))
			if e != nil {
				t.Error(e)
				return
			}
			c := bindingContext("")
			c.configuration = app
			r, e := Validate(c, i)
			if e != nil || r.Errors[0].Message != fmt.Sprint(i) {
				t.Error(r, e)
			}
			r.Errors[0].Message = "mutated"
		}(i)
	}
	wg.Wait()
	for _, f := range []ValidationLocalizer{func(context.Context, ValidationMessage) (string, error) { panic("SECRET") }, func(context.Context, ValidationMessage) (string, error) { return "", context.DeadlineExceeded }} {
		_, e := ValidateWith(context.Background(), 1, v.Localize(f))
		if e == nil {
			t.Fatal("localizer fault accepted")
		}
	}
	a, e := New("/").ConfigureValidation(WithValidationLocalizer("loc", func(context.Context, ValidationMessage) (string, error) { return "", nil }))
	if e != nil {
		t.Fatal(e)
	}
	if _, e := a.ConfigureValidation(WithValidationLocalizer("other", func(context.Context, ValidationMessage) (string, error) { return "", nil })); e == nil {
		t.Fatal("second localizer accepted")
	}
	if _, e := a.ConfigureValidation(ReplaceValidationLocalizer("loc", func(context.Context, ValidationMessage) (string, error) { return "", nil })); e != nil {
		t.Fatal(e)
	}
}
func TestValidationNestedAndFluentImmutability(t *testing.T) {
	child := ValidatorFunc[string](func(context.Context, string) (ValidationResult, error) {
		return ValidationResult{Errors: []ValidationIssue{{Field: ""}, {Field: "[0].Name"}, {Field: "Leaf"}}}, nil
	})
	r, e := ValidateWith(context.Background(), "", Nested("Root", func(m string) string { return m }, child))
	if e != nil {
		t.Fatal(e)
	}
	if got := []string{r.Errors[0].Field, r.Errors[1].Field, r.Errors[2].Field}; !reflect.DeepEqual(got, []string{"Root", "Root[0].Name", "Root.Leaf"}) {
		t.Fatal(got)
	}
	original := Rules[string]()
	a := original.Check("", "a", "", func(context.Context, string) (bool, error) { return false, nil })
	b := original.Check("", "b", "", func(context.Context, string) (bool, error) { return false, nil })
	for _, tc := range []struct {
		v    Validator[string]
		code string
	}{{a, "a"}, {b, "b"}} {
		r, e := ValidateWith(context.Background(), "", tc.v)
		if e != nil || len(r.Errors) != 1 || !strings.EqualFold(r.Errors[0].Code, tc.code) {
			t.Fatal(r, e)
		}
	}
}

func TestValidationScopeBetweenComposedCallbacksAndNilInterface(t *testing.T) {
	c := bindingContext("")
	calls := 0
	first := ValidatorFunc[any](func(context.Context, any) (ValidationResult, error) {
		c.scope.closed = true
		return ValidationResult{}, nil
	})
	second := ValidatorFunc[any](func(context.Context, any) (ValidationResult, error) { calls++; return ValidationResult{}, nil })
	app, e := New("/").ConfigureValidation(WithValidator("nil-interface", ComposeValidators[any](first, second)))
	if e != nil {
		t.Fatal(e)
	}
	c.configuration = app
	if _, e := Validate[any](c, nil); !errors.Is(e, ErrRequestScopeClosed) || calls != 0 {
		t.Fatal(e, calls)
	}
	c.scope.closed = false
	app, e = New("/").ConfigureValidation(WithValidator("any", second))
	if e != nil {
		t.Fatal(e)
	}
	c.configuration = app
	if r, e := Validate[any](c, nil); e != nil || !r.IsValid() || calls != 1 {
		t.Fatal(r, e, calls)
	}
}
func TestValidationBindingFaultTreePriority(t *testing.T) {
	input := &BindingError{Kind: BindingErrorInput, Fields: []BindingFieldError{{Code: "bad", Message: "safe"}}}
	for _, cause := range []error{&BindingError{Kind: BindingErrorConfiguration}, context.Canceled, ErrInvalidConfiguration, &callbackPanicError{cause: errors.New("secret")}, &ValidationError{Kind: ValidationErrorInfrastructure}} {
		if _, ok := validationBindingReply(errors.Join(input, cause)); ok {
			t.Fatalf("fatal tree handled: %v", cause)
		}
	}
	if r, ok := validationBindingReply(&BindingError{Kind: BindingErrorLimit}); !ok || r.StatusCode != 413 {
		t.Fatal(r, ok)
	}
}

func TestValidationExactDefinedAndPointerTypes(t *testing.T) {
	type defined int
	app, e := New("/").ConfigureValidation(WithValidator("integer", Rules[int]()), WithValidator("pointer", Rules[*int]()))
	if e != nil {
		t.Fatal(e)
	}
	c := bindingContext("")
	c.configuration = app
	if r, e := Validate(c, (*int)(nil)); e != nil || !r.IsValid() {
		t.Fatal(r, e)
	}
	if _, e := Validate(c, defined(0)); !errors.Is(e, ErrMissingValidator) {
		t.Fatal(e)
	}
}
