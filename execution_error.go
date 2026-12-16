package nancygx

import "errors"

type ExecutionStage string
type ExecutionError struct {
	Stage ExecutionStage
	Cause error
}

func (e *ExecutionError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause == nil {
		return string(e.Stage)
	}
	return string(e.Stage) + ": " + e.Cause.Error()
}
func (e *ExecutionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

const (
	StageRequestStartup    ExecutionStage = "request-startup"
	StageRouting           ExecutionStage = "routing"
	StageDependency        ExecutionStage = "dependency"
	StageModuleState       ExecutionStage = "module-state"
	StageApplicationBefore ExecutionStage = "application-before"
	StageModuleBefore      ExecutionStage = "module-before"
	StageHandler           ExecutionStage = "handler"
	StageModuleAfter       ExecutionStage = "module-after"
	StageApplicationAfter  ExecutionStage = "application-after"
	StageModuleError       ExecutionStage = "module-error"
	StageApplicationError  ExecutionStage = "application-error"
	StageStatusCode        ExecutionStage = "status-code"
	StageResponse          ExecutionStage = "response"
	StageBinding           ExecutionStage = "binding"
	StageRendering         ExecutionStage = "rendering"
)

func (c *Context) ExecutionError() *ExecutionError {
	if c.failure == nil {
		return nil
	}
	return &ExecutionError{ExecutionStage(c.failureStage), c.failure}
}
func (c *Context) recordFailure(stage ExecutionStage, err error) {
	var typed *ExecutionError
	if errors.As(err, &typed) {
		stage = typed.Stage
	}
	// Stage discovery must not discard enclosing wrappers, joined branches, or
	// the callback panic marker that sanitizes development error output.
	c.failure = err
	c.failureStage = string(stage)
}
