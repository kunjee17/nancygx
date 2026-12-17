package nancygx

import (
	"context"
	"errors"
	"reflect"
	"strings"
)

type ValidationMessage struct{ Field, Code, Message string }
type ValidationLocalizer func(context.Context, ValidationMessage) (string, error)
type ValidationOption struct {
	name     string
	key      reflect.Type
	replace  bool
	validate func(context.Context, any) (ValidationResult, error)
	localize ValidationLocalizer
}

func WithValidator[T any](name string, v Validator[T]) ValidationOption {
	o := ValidationOption{name: name, key: reflect.TypeFor[T]()}
	if !validationNil(v) {
		o.validate = func(ctx context.Context, m any) (ValidationResult, error) {
			if m == nil {
				var zero T
				return ValidateWith(ctx, zero, v)
			}
			return ValidateWith(ctx, m.(T), v)
		}
	}
	return o
}
func ReplaceValidator[T any](name string, v Validator[T]) ValidationOption {
	o := WithValidator(name, v)
	o.replace = true
	return o
}
func WithValidationLocalizer(name string, f ValidationLocalizer) ValidationOption {
	return ValidationOption{name: name, localize: f}
}
func ReplaceValidationLocalizer(name string, f ValidationLocalizer) ValidationOption {
	o := WithValidationLocalizer(name, f)
	o.replace = true
	return o
}
func validationRegister(options []ValidationOption, o ValidationOption) ([]ValidationOption, error) {
	if o.name == "" || strings.TrimSpace(o.name) != o.name || (o.validate == nil && o.localize == nil) {
		return nil, validationError(invalidValidation())
	}
	index := -1
	for i, old := range options {
		if old.name == o.name || (old.localize != nil && o.localize != nil) {
			if old.name != o.name || old.key != o.key {
				return nil, validationError(invalidValidation())
			}
			index = i
		}
	}
	if (index >= 0) != o.replace {
		return nil, validationError(invalidValidation())
	}
	o.replace = false
	out := append([]ValidationOption(nil), options...)
	if index >= 0 {
		out[index] = o
	} else {
		out = append(out, o)
	}
	return out, nil
}
func (n *Nancy) ConfigureValidation(options ...ValidationOption) (*Nancy, error) {
	s := n.Clone()
	for _, o := range options {
		var e error
		s.validationOptions, e = validationRegister(s.validationOptions, o)
		if e != nil {
			return nil, e
		}
	}
	return s, nil
}
func validationActive(c *Context) error {
	if c == nil || c.Request == nil || c.scope == nil {
		return validationError(errors.Join(invalidValidation(), ErrRequestScopeClosed))
	}
	c.scope.mu.Lock()
	closed := c.scope.closed
	c.scope.mu.Unlock()
	if closed {
		return validationError(errors.Join(invalidValidation(), ErrRequestScopeClosed))
	}
	return validationError(c.Request.Context().Err())
}
func validationLocalize(ctx context.Context, r ValidationResult, f ValidationLocalizer) (ValidationResult, error) {
	out := ValidationResult{Errors: append([]ValidationIssue(nil), r.Errors...)}
	for i, issue := range out.Errors {
		var message string
		e := validationCallback(ctx, func() error { var err error; message, err = f(ctx, ValidationMessage(issue)); return err })
		if e != nil {
			return ValidationResult{}, validationError(e)
		}
		if message != "" {
			out.Errors[i].Message = message
		}
	}
	return out, nil
}
func Validate[T any](c *Context, model T) (ValidationResult, error) {
	if e := validationActive(c); e != nil {
		return ValidationResult{}, e
	}
	var result ValidationResult
	var localizer ValidationLocalizer
	ctx := context.WithValue(c.Request.Context(), validationScopeKey{}, func() error { return validationActive(c) })
	found := false
	if n, ok := c.configuration.(*Nancy); ok {
		for _, o := range n.validationOptions {
			if o.localize != nil {
				localizer = o.localize
				continue
			}
			if o.key != reflect.TypeFor[T]() {
				continue
			}
			found = true
			if e := validationActive(c); e != nil {
				return ValidationResult{}, e
			}
			r, e := o.validate(ctx, model)
			if e != nil {
				return ValidationResult{}, e
			}
			result.Errors = append(result.Errors, r.Errors...)
		}
	}
	if !found {
		return ValidationResult{}, validationFault(ValidationErrorMissing, errors.Join(ErrMissingValidator, ErrInvalidConfiguration))
	}
	if e := validationActive(c); e != nil {
		return ValidationResult{}, e
	}
	if localizer != nil {
		// Observe scope lifetime before every application localization callback.
		f := localizer
		localizer = func(ctx context.Context, m ValidationMessage) (string, error) {
			if e := validationActive(c); e != nil {
				return "", e
			}
			return f(ctx, m)
		}
		var e error
		result, e = validationLocalize(ctx, result, localizer)
		if e != nil {
			return ValidationResult{}, e
		}
	}
	if e := validationActive(c); e != nil {
		return ValidationResult{}, e
	}
	return result, nil
}
