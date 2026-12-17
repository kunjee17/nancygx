package nancygx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

type ValidationFailure struct {
	Kind   string            `json:"kind"`
	Errors []ValidationIssue `json:"errors"`
}

func BindAndValidate[T any](c *Context, options ...BindingOptions) (T, ValidationResult, error) {
	m, e := Bind[T](c, options...)
	if e != nil {
		var zero T
		return zero, ValidationResult{}, e
	}
	r, e := Validate(c, m)
	if e != nil {
		var zero T
		return zero, ValidationResult{}, e
	}
	return m, r, nil
}
func validationReply(status int, kind string, issues []ValidationIssue) Response {
	data, _ := json.Marshal(ValidationFailure{Kind: kind, Errors: issues})
	return Bytes(data).WithStatus(status).WithHeader("Content-Type", "application/json")
}
func validationBindingReply(err error) (Response, bool) {
	var p *callbackPanicError
	var bp *bindingPanicFault
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrInvalidConfiguration) || errors.As(err, &p) || errors.As(err, &bp) {
		return Response{}, false
	}
	if bindingHasFatal(err) {
		return Response{}, false
	}
	var b *BindingError
	if !errors.As(err, &b) || b == nil {
		return Response{}, false
	}
	status := 0
	switch b.Kind {
	case BindingErrorInput:
		status = http.StatusBadRequest
	case BindingErrorLimit:
		status = http.StatusRequestEntityTooLarge
	case BindingErrorUnsupportedMedia:
		status = http.StatusUnsupportedMediaType
	}
	if status == 0 {
		return Response{}, false
	}
	issues := make([]ValidationIssue, len(b.Fields))
	for i, f := range b.Fields {
		issues[i] = ValidationIssue(f)
	}
	return validationReply(status, "binding", issues), true
}

// Inspect the complete tree: an outer input error must not conceal a fatal branch.
func bindingHasFatal(err error) bool {
	if b, ok := err.(*BindingError); ok && (b == nil || b.Kind == BindingErrorConfiguration || b.Kind == BindingErrorCanceled) {
		return true
	}
	if _, ok := err.(*ValidationError); ok {
		return true
	}
	if many, ok := err.(interface{ Unwrap() []error }); ok {
		for _, e := range many.Unwrap() {
			if bindingHasFatal(e) {
				return true
			}
		}
	}
	if one, ok := err.(interface{ Unwrap() error }); ok {
		if e := one.Unwrap(); e != nil {
			return bindingHasFatal(e)
		}
	}
	return false
}

// BindValidated opts into safe JSON client failures before invoking business logic.
func BindValidated[T any](business func(*Context, T) (Response, error), options ...BindingOptions) func(*Context) (Response, error) {
	owned := append([]BindingOptions(nil), options...)
	for i := range owned {
		owned[i] = bindingOptionsCopy(owned[i])
	}
	return func(c *Context) (Response, error) {
		if business == nil {
			return Response{}, validationError(invalidValidation())
		}
		m, r, e := BindAndValidate[T](c, owned...)
		if e != nil {
			if response, ok := validationBindingReply(e); ok {
				return response, nil
			}
			return Response{}, e
		}
		if !r.IsValid() {
			return validationReply(http.StatusUnprocessableEntity, "validation", r.Errors), nil
		}
		if e := validationActive(c); e != nil {
			return Response{}, e
		}
		return business(c, m)
	}
}
