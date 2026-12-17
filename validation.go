package nancygx

import (
	"context"
	"errors"
	"net/http"
	"reflect"
)

// Validator checks a domain model without depending on HTTP or a validation library.
type Validator[T any] interface {
	Validate(context.Context, T) (ValidationResult, error)
}
type ValidatorFunc[T any] func(context.Context, T) (ValidationResult, error)

func (f ValidatorFunc[T]) Validate(ctx context.Context, model T) (ValidationResult, error) {
	return f(ctx, model)
}

// ValidationIssue contains trusted policy metadata, never a submitted value.
type ValidationIssue struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}
type ValidationResult struct {
	Errors []ValidationIssue `json:"errors"`
}

func (r ValidationResult) IsValid() bool { return len(r.Errors) == 0 }
func (r ValidationResult) Grouped() map[string][]ValidationIssue {
	out := map[string][]ValidationIssue{}
	for _, e := range r.Errors {
		out[e.Field] = append(out[e.Field], e)
	}
	return out
}

type ValidationErrorKind string

const (
	ValidationErrorMissing        ValidationErrorKind = "missing"
	ValidationErrorConfiguration  ValidationErrorKind = "configuration"
	ValidationErrorCanceled       ValidationErrorKind = "canceled"
	ValidationErrorInfrastructure ValidationErrorKind = "infrastructure"
	StageValidation               ExecutionStage      = "validation"
)

var (
	ErrValidation        = errors.New("nancygx: validation failed")
	ErrMissingValidator  = errors.New("nancygx: missing validator")
	ErrInvalidValidation = errors.New("nancygx: invalid validation")
)

type ValidationError struct {
	Kind  ValidationErrorKind `json:"kind"`
	Cause error               `json:"-" bind:"-"`
}

func (*ValidationError) Error() string { return "nancygx: validation failed" }
func (e *ValidationError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}
func (*ValidationError) Is(target error) bool { return target == ErrValidation }
func validationFault(kind ValidationErrorKind, cause error) error {
	return &ExecutionError{Stage: StageValidation, Cause: &ValidationError{Kind: kind, Cause: cause}}
}
func invalidValidation() error { return errors.Join(ErrInvalidValidation, ErrInvalidConfiguration) }
func validationError(err error) error {
	if err == nil {
		return nil
	}
	kind := ValidationErrorInfrastructure
	var p *callbackPanicError
	switch {
	case errors.As(err, &p):
		kind = ValidationErrorConfiguration
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		kind = ValidationErrorCanceled
	case errors.Is(err, ErrMissingValidator):
		kind = ValidationErrorMissing
	case errors.Is(err, ErrInvalidValidation) || errors.Is(err, ErrInvalidConfiguration):
		kind = ValidationErrorConfiguration
	}
	return validationFault(kind, err)
}
func validationNil(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Func, reflect.Map, reflect.Slice, reflect.Chan:
		return v.IsNil()
	}
	return false
}
func validationCallback(ctx context.Context, f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			if p == http.ErrAbortHandler {
				panic(p)
			}
			cause := invalidValidation()
			if e, ok := p.(error); ok {
				cause = errors.Join(cause, e)
			}
			err = &callbackPanicError{cause: cause}
		}
	}()
	if ctx == nil {
		return invalidValidation()
	}
	if err = validationContextActive(ctx); err != nil {
		return err
	}
	err = f()
	if err == http.ErrAbortHandler {
		panic(err)
	}
	return errors.Join(err, validationContextActive(ctx))
}

type validationScopeKey struct{}

func validationContextActive(ctx context.Context) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if active, ok := ctx.Value(validationScopeKey{}).(func() error); ok {
		return active()
	}
	return nil
}

// ValidateWith guards callbacks and owns the returned error slice. Models remain borrowed.
func ValidateWith[T any](ctx context.Context, model T, validator Validator[T]) (ValidationResult, error) {
	var result ValidationResult
	err := validationCallback(ctx, func() error {
		if validationNil(validator) {
			return invalidValidation()
		}
		var e error
		result, e = validator.Validate(ctx, model)
		return e
	})
	if err != nil {
		return ValidationResult{}, validationError(err)
	}
	result.Errors = append([]ValidationIssue(nil), result.Errors...)
	return result, nil
}

// ComposeValidators preserves argument and error order, stopping only on a fault.
func ComposeValidators[T any](validators ...Validator[T]) Validator[T] {
	owned := append([]Validator[T](nil), validators...)
	return ValidatorFunc[T](func(ctx context.Context, model T) (ValidationResult, error) {
		var result ValidationResult
		for _, v := range owned {
			r, e := ValidateWith(ctx, model, v)
			if e != nil {
				return ValidationResult{}, e
			}
			result.Errors = append(result.Errors, r.Errors...)
		}
		if ctx == nil {
			return ValidationResult{}, validationError(invalidValidation())
		}
		if e := ctx.Err(); e != nil {
			return ValidationResult{}, validationError(e)
		}
		return result, nil
	})
}
