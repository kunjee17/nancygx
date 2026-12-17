package nancygx

import (
	"context"
	"math"
	"strings"
	"unicode/utf8"
)

type ValidationRules[T any] struct {
	validators []Validator[T]
	localize   ValidationLocalizer
	invalid    bool
}

func Rules[T any]() ValidationRules[T] { return ValidationRules[T]{} }
func (r ValidationRules[T]) Use(v Validator[T]) ValidationRules[T] {
	r.validators = append(append([]Validator[T](nil), r.validators...), v)
	return r
}
func (r ValidationRules[T]) Check(field, code, message string, predicate func(context.Context, T) (bool, error)) ValidationRules[T] {
	return r.Use(ValidatorFunc[T](func(ctx context.Context, m T) (ValidationResult, error) {
		if predicate == nil {
			return ValidationResult{}, invalidValidation()
		}
		ok, e := predicate(ctx, m)
		if e != nil {
			return ValidationResult{}, e
		}
		if ok {
			return ValidationResult{}, nil
		}
		return ValidationResult{Errors: []ValidationIssue{{field, code, message}}}, nil
	}))
}
func (r ValidationRules[T]) Localize(f ValidationLocalizer) ValidationRules[T] {
	r.localize = f
	r.invalid = f == nil
	return r
}
func (r ValidationRules[T]) Validate(ctx context.Context, m T) (ValidationResult, error) {
	if r.invalid {
		return ValidationResult{}, validationError(invalidValidation())
	}
	result, e := ComposeValidators(r.validators...).Validate(ctx, m)
	if e != nil {
		return ValidationResult{}, e
	}
	if r.localize != nil {
		return validationLocalize(ctx, result, r.localize)
	}
	return result, nil
}
func Required[T any, V comparable](field string, get func(T) V) Validator[T] {
	return Rules[T]().Check(field, "required", "value is required", func(_ context.Context, m T) (bool, error) {
		if get == nil {
			return false, invalidValidation()
		}
		var zero V
		return get(m) != zero, nil
	})
}
func Length[T any](field string, get func(T) string, min, max int) Validator[T] {
	return Rules[T]().Check(field, "length", "length is outside allowed range", func(_ context.Context, m T) (bool, error) {
		if get == nil || min < 0 || max < min {
			return false, invalidValidation()
		}
		n := utf8.RuneCountInString(get(m))
		return n >= min && n <= max, nil
	})
}

type ValidationNumber interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64
}

func validationFinite[V ValidationNumber](v V) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}
func Range[T any, V ValidationNumber](field string, get func(T) V, min, max V) Validator[T] {
	return Rules[T]().Check(field, "range", "value is outside allowed range", func(_ context.Context, m T) (bool, error) {
		if get == nil || max < min || !validationFinite(min) || !validationFinite(max) {
			return false, invalidValidation()
		}
		v := get(m)
		return validationFinite(v) && v >= min && v <= max, nil
	})
}
func Nested[T, V any](field string, get func(T) V, validator Validator[V]) Validator[T] {
	return ValidatorFunc[T](func(ctx context.Context, m T) (ValidationResult, error) {
		return ValidateWith(ctx, m, ValidatorFunc[T](func(ctx context.Context, m T) (ValidationResult, error) {
			if get == nil {
				return ValidationResult{}, invalidValidation()
			}
			r, e := ValidateWith(ctx, get(m), validator)
			if e != nil {
				return ValidationResult{}, e
			}
			for i := range r.Errors {
				p := r.Errors[i].Field
				switch {
				case field == "":
				case p == "":
					r.Errors[i].Field = field
				case strings.HasPrefix(p, "["):
					r.Errors[i].Field = field + p
				default:
					r.Errors[i].Field = field + "." + p
				}
			}
			return r, nil
		}))
	})
}
