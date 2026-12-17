package nancygx

import "errors"

type BindingErrorKind string

const (
	BindingErrorInput            BindingErrorKind = "input"
	BindingErrorLimit            BindingErrorKind = "limit"
	BindingErrorUnsupportedMedia BindingErrorKind = "media"
	BindingErrorConfiguration    BindingErrorKind = "configuration"
	BindingErrorCanceled         BindingErrorKind = "canceled"
)

var (
	ErrBinding            = errors.New("nancygx: binding failed")
	ErrInvalidBinding     = errors.New("nancygx: invalid binding")
	ErrUnsupportedBinding = errors.New("nancygx: unsupported binding")
	ErrBindingLimit       = errors.New("nancygx: binding limit")
)

type BindingFieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}
type BindingError struct {
	Kind   BindingErrorKind    `json:"kind"`
	Fields []BindingFieldError `json:"fields"`
	Cause  error               `json:"-" bind:"-"`
}

func (e *BindingError) Error() string { return "nancygx: binding failed" }
func (e *BindingError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}
func (e *BindingError) Is(target error) bool { return target == ErrBinding }
func bindingFailure(kind BindingErrorKind, code, path string, cause error) error {
	return &ExecutionError{Stage: StageBinding, Cause: &BindingError{Kind: kind, Fields: []BindingFieldError{{Field: path, Code: code, Message: "binding field rejected"}}, Cause: cause}}
}
