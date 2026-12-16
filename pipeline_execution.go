package nancygx

import (
	"context"
	"errors"
	"net/http"
)

func runBefore(c *Context, p Pipeline[BeforeHandler], stage ExecutionStage) (halt bool, err error) {
	for _, h := range p.items {
		var r *Response
		err = requestCallback(func() error { var e error; r, e = h.hook(c); return e })
		if err != nil {
			c.recordFailure(stage, err)
			return false, err
		}
		if r != nil {
			c.Response = r
			return true, nil
		}
	}
	return false, nil
}
func runAfter(c *Context, p Pipeline[AfterHandler], stage ExecutionStage) error {
	for _, h := range p.items {
		if err := requestCallback(func() error { return h.hook(c) }); err != nil {
			c.recordFailure(stage, err)
			return err
		}
	}
	return nil
}
func runErrors(c *Context, p Pipeline[ErrorHandler], stage ExecutionStage) bool {
	for _, h := range p.items {
		var r *Response
		err := requestCallback(func() error { var e error; r, e = h.hook(c, c.ExecutionError()); return e })
		if err != nil {
			c.recordFailure(stage, err)
			return false
		}
		if r != nil {
			c.Response = r
			return true
		}
	}
	return false
}
func (n *Nancy) globalError(c *Context) {
	if c.errorAttempt {
		r := Status(500)
		c.Response = &r
		return
	}
	c.errorAttempt = true
	if !runErrors(c, n.pipelines.OnError, StageApplicationError) {
		r := Status(cancellationStatus(c))
		if cfg, e := Config[TracingConfig](c); e == nil && cfg.Enabled && cfg.DisplayErrorTraces && c.failure != nil {
			r = Text(c.ExecutionError().Error()).WithStatus(r.StatusCode)
		}
		c.Response = &r
	}
}
func (n *Nancy) moduleExecution(r *route, c *Context) bool {
	err := n.moduleStages(r, c)
	if err == nil {
		return true
	}
	if c.failureStage == string(StageResponse) {
		n.globalError(c)
		return false
	}
	if runErrors(c, r.pipelines.OnError, StageModuleError) {
		return true
	}
	n.globalError(c)
	return false
}
func (n *Nancy) moduleStages(r *route, c *Context) error {
	f := r.state
	if r.ModuleID != "" {
		overrides, _ := c.Request.Context().Value(stateOverridesKey{}).(map[string]any)
		if v, ok := overrides[r.ModuleID]; ok {
			c.ModuleState = v
			f = nil
		}
	}
	if f != nil {
		err := requestCallback(func() error { var e error; c.ModuleState, e = f(c); return e })
		if err != nil {
			c.recordFailure(StageModuleState, err)
			return err
		}
	}
	halt := false
	for _, h := range r.before {
		var res *Response
		err := requestCallback(func() error { res = h(c); return nil })
		if err != nil {
			c.recordFailure(StageModuleBefore, err)
			return err
		}
		if res != nil {
			c.Response = res
			halt = true
			break
		}
	}
	if !halt {
		var err error
		halt, err = runBefore(c, r.pipelines.Before, StageModuleBefore)
		if err != nil {
			return err
		}
	}
	if !halt {
		var res Response
		err := requestCallback(func() error { var e error; res, e = r.handler(c); return e })
		if err != nil {
			c.recordFailure(StageHandler, err)
			return err
		}
		c.Response = &res
	}
	if !n.normalize(c) {
		return c.failure
	}
	return runAfter(c, r.pipelines.After, StageModuleAfter)
}
func (n *Nancy) normalize(c *Context) bool {
	var value any = c.Response
	if c.Response == nil {
		value = nil
	}
	r, err := ToResponse(value)
	if err != nil {
		c.recordFailure(StageResponse, err)
		return false
	}
	c.Response = &r
	return true
}
func (n *Nancy) completeResponse(c *Context, after bool) {
	if after {
		if !n.normalize(c) {
			n.globalError(c)
		} else if runAfter(c, n.pipelines.After, StageApplicationAfter) != nil {
			n.globalError(c)
		}
	}
	if !n.normalize(c) {
		n.globalError(c)
		if !n.normalize(c) {
			r := Status(500)
			c.Response = &r
		}
	}
	n.applyStatus(c)
}
func (n *Nancy) applyStatus(c *Context) {
	for _, h := range n.statusHandlers {
		if !n.normalize(c) {
			safe := Status(500)
			c.Response = &safe
			return
		}
		var r *Response
		err := requestCallback(func() error { var e error; r, e = h.hook(c); return e })
		if err != nil {
			c.recordFailure(StageStatusCode, err)
			safe := Status(500)
			c.Response = &safe
			return
		}
		if r != nil {
			c.Response = r
			if !n.normalize(c) {
				safe := Status(500)
				c.Response = &safe
			}
			return
		}
	}
	if !n.normalize(c) {
		safe := Status(500)
		c.Response = &safe
	}
}
func (n *Nancy) selectExecution(c *Context) (*route, error) {
	request := withExecution(c.Request, c)
	path, valid := n.routingPath(request)
	if !valid {
		r := Text("Bad request\n").WithStatus(400)
		c.Response = &r
		return nil, nil
	}
	method := request.Method
	if method == http.MethodHead && !n.explicitHead {
		method = http.MethodGet
	}
	candidates, err := n.candidates(request, method, path)
	if err != nil {
		return nil, err
	}
	if len(candidates) > 0 {
		r, chosen, e := n.choose(request, candidates)
		if e != nil {
			return nil, e
		}
		if r != nil {
			*c = *chosen
			return r, nil
		}
		res := Text("Not found\n").WithStatus(404)
		c.Response = &res
		return nil, nil
	}
	res, err := n.methodResponse(request, path)
	if err != nil {
		return nil, err
	}
	c.Response = &res
	return nil, nil
}
func (n *Nancy) executeRequest(c *Context) (*route, bool) {
	if err := n.startRequest(c); err != nil {
		n.globalError(c)
		return nil, false
	}
	halt, err := runBefore(c, n.pipelines.Before, StageApplicationBefore)
	if err != nil {
		n.globalError(c)
		return nil, false
	}
	if halt {
		return nil, true
	}
	r, err := n.selectExecution(c)
	if err != nil {
		c.recordFailure(StageRouting, err)
		n.globalError(c)
		return nil, false
	}
	return r, true
}

// cancellationStatus only maps a failure that actually carries this request's cause.
func cancellationStatus(c *Context) int {
	cause := context.Cause(c.Request.Context())
	if cause != nil && errors.Is(c.ExecutionError(), cause) {
		if errors.Is(c.Request.Context().Err(), context.DeadlineExceeded) {
			return 504
		}
		return 408
	}
	return 500
}
