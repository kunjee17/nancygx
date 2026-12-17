// Package validationtags provides optional declarative validation without coupling
// the root runtime to a third-party tag library.
package validationtags

import (
	"context"
	"errors"
	"reflect"
	"sort"

	validator "github.com/go-playground/validator/v10"
	n "github.com/kunjee17/nancygx"
)

// Config is startup-only. Setup must not retain/mutate the owned validator after return.
type Config struct {
	Setup    func(*validator.Validate) error
	MaxDepth int
	MaxNodes int
}

func configuration(cause error) error {
	return &n.ExecutionError{Stage: n.StageValidation, Cause: &n.ValidationError{Kind: n.ValidationErrorConfiguration, Cause: errors.Join(n.ErrInvalidValidation, n.ErrInvalidConfiguration, cause)}}
}
func normalize(config []Config) (Config, error) {
	if len(config) > 1 {
		return Config{}, configuration(nil)
	}
	var c Config
	if len(config) == 1 {
		c = config[0]
	}
	if c.MaxDepth == 0 {
		c.MaxDepth = 64
	}
	if c.MaxNodes == 0 {
		c.MaxNodes = 10000
	}
	if c.MaxDepth < 0 || c.MaxDepth > 256 || c.MaxNodes < 0 || c.MaxNodes > 1000000 {
		return Config{}, configuration(nil)
	}
	return c, nil
}

// New owns a fresh instance with required nonpointer struct semantics enabled.
// T must be a struct or *struct. A nil model pointer is a required-data failure.
func New[T any](config ...Config) (n.Validator[T], error) {
	c, e := normalize(config)
	if e != nil {
		return nil, e
	}
	t := reflect.TypeFor[T]()
	base := t
	if base.Kind() == reflect.Pointer {
		base = base.Elem()
	}
	if base.Kind() != reflect.Struct {
		return nil, configuration(nil)
	}
	var owned *validator.Validate
	_, e = n.ValidateWith(context.Background(), struct{}{}, n.ValidatorFunc[struct{}](func(context.Context, struct{}) (n.ValidationResult, error) {
		owned = validator.New(validator.WithRequiredStructEnabled())
		if c.Setup != nil {
			if e := c.Setup(owned); e != nil {
				return n.ValidationResult{}, configuration(e)
			}
		}
		return n.ValidationResult{}, nil
	}))
	if e != nil {
		return nil, e
	}
	raw := n.ValidatorFunc[T](func(ctx context.Context, m T) (n.ValidationResult, error) { return validate(ctx, m, owned, c, base) })
	return n.ValidatorFunc[T](func(ctx context.Context, m T) (n.ValidationResult, error) { return n.ValidateWith(ctx, m, raw) }), nil
}
func validate[T any](ctx context.Context, m T, v *validator.Validate, c Config, base reflect.Type) (n.ValidationResult, error) {
	value := reflect.ValueOf(m)
	if value.Kind() == reflect.Pointer && value.IsNil() {
		return invalid("required", "value is required"), nil
	}
	walk := graphWalk{ctx: ctx, config: c, active: map[identity]bool{}}
	if ok, e := walk.visit(value, 0); e != nil {
		return n.ValidationResult{}, e
	} else if !ok {
		return invalid("structure", "model structure is invalid"), nil
	}
	err := v.StructCtx(ctx, m)
	if err == nil {
		return n.ValidationResult{}, nil
	}
	var failures validator.ValidationErrors
	if !errors.As(err, &failures) {
		return n.ValidationResult{}, configuration(err)
	}
	issues := make([]n.ValidationIssue, 0, len(failures))
	for _, f := range failures {
		code := f.ActualTag()
		if !identifier(code) {
			code = "invalid"
		}
		issues = append(issues, n.ValidationIssue{Field: safePath(base, f.StructNamespace()), Code: code, Message: "value is invalid"})
	}
	sort.SliceStable(issues, func(i, j int) bool {
		a, b := issues[i], issues[j]
		if a.Field != b.Field {
			return a.Field < b.Field
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return a.Message < b.Message
	})
	return n.ValidationResult{Errors: issues}, nil
}
func invalid(code, message string) n.ValidationResult {
	return n.ValidationResult{Errors: []n.ValidationIssue{{Code: code, Message: message}}}
}
func identifier(s string) bool {
	if s == "" {
		return false
	}
	for _, b := range []byte(s) {
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_') {
			return false
		}
	}
	return true
}
