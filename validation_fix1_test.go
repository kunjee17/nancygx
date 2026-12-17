package nancygx

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestValidationTypedNilFaultTraversal(t *testing.T) {
	var nilValidation *ValidationError
	var nilBinding *BindingError
	var nilExecution *ExecutionError
	marker := errors.New("retained cause")
	for _, tc := range []struct {
		name  string
		cause error
		kind  ValidationErrorKind
	}{
		{"direct", nilValidation, ValidationErrorInfrastructure},
		{"wrapped", fmt.Errorf("wrapped: %w", nilValidation), ValidationErrorInfrastructure},
		{"joined", errors.Join(nilValidation, marker), ValidationErrorInfrastructure},
		{"joined canceled", errors.Join(nilValidation, context.Canceled), ValidationErrorCanceled},
		{"joined configuration", errors.Join(nilValidation, ErrInvalidConfiguration), ValidationErrorConfiguration},
		{"nil binding", nilBinding, ValidationErrorInfrastructure},
		{"nil execution", nilExecution, ValidationErrorInfrastructure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("typed-nil fault escaped helper as panic: %v", p)
				}
			}()
			r, e := ValidateWith(context.Background(), 1, ValidatorFunc[int](func(context.Context, int) (ValidationResult, error) {
				return ValidationResult{Errors: []ValidationIssue{{Code: "discarded"}}}, tc.cause
			}))
			var ex *ExecutionError
			var fault *ValidationError
			if e == nil || len(r.Errors) != 0 || !errors.As(e, &ex) || ex == nil || ex.Stage != StageValidation || !errors.As(e, &fault) || fault == nil || fault.Kind != tc.kind || !errors.Is(e, tc.cause) {
				t.Fatalf("unsafe fault/result: %+v %v", r, e)
			}
			if tc.name == "joined" && !errors.Is(e, marker) {
				t.Fatal("joined cause lost")
			}
		})
	}
}
func TestValidationTypedNilBindingClientMapping(t *testing.T) {
	var b *BindingError
	var v *ValidationError
	input := &BindingError{Kind: BindingErrorInput, Fields: []BindingFieldError{{Code: "invalid", Message: "safe"}}}
	for _, e := range []error{b, v, errors.Join(input, b), errors.Join(input, v), fmt.Errorf("wrapped: %w", b)} {
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("typed-nil classifier panic: %v", p)
				}
			}()
			if !bindingHasFatal(e) {
				t.Error("typed-nil fault not fatal")
			}
			if _, ok := validationBindingReply(e); ok {
				t.Error("typed-nil fault mapped as client input")
			}
		}()
	}
}

func TestValidationTypedNilBindingSourceClassification(t *testing.T) {
	defer func() {
		if p := recover(); p != nil {
			t.Errorf("typed-nil binding source classifier panic: %v", p)
		}
	}()
	var b *BindingError
	if kind := bindingErrorKind(b); kind != BindingErrorConfiguration {
		t.Fatalf("typed-nil binding source classified as %s", kind)
	}
}
