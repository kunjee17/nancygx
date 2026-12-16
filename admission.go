package nancygx

import (
	"context"
	"time"
)

// AdmissionConfig bounds cooperative request execution. Zero values impose no limits.
// Queue waiting is event driven; strict FIFO ordering is not promised.
type AdmissionConfig struct {
	MaxConcurrent, MaxQueued     int
	QueueTimeout, RequestTimeout time.Duration
}

func DefaultAdmissionConfig() AdmissionConfig { return AdmissionConfig{} }
func validateAdmission(v AdmissionConfig) error {
	if v.MaxConcurrent < 0 || v.MaxConcurrent > 1000000 || v.MaxQueued < 0 || v.MaxQueued > 1000000 || v.QueueTimeout < 0 || v.RequestTimeout < 0 {
		return ErrInvalidConfiguration
	}
	if v.MaxConcurrent == 0 && (v.MaxQueued != 0 || v.QueueTimeout != 0) {
		return ErrInvalidConfiguration
	}
	return nil
}
func requestBudget(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout > 0 {
		return context.WithTimeout(ctx, timeout)
	}
	return context.WithCancel(ctx)
}
func admissionContextStatus(ctx context.Context) int {
	if ctx.Err() == context.DeadlineExceeded {
		return 504
	}
	return 408
}

// admit counts parked requests as owned work until they leave this function.
func (a *Application) admit(ctx context.Context) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.ready || a.stopping {
		return 503
	}
	if a.admission != (AdmissionConfig{}) && ctx.Err() != nil {
		return admissionContextStatus(ctx)
	}
	if a.admission.MaxConcurrent == 0 || a.running < a.admission.MaxConcurrent {
		a.active++
		a.running++
		return 0
	}
	if a.queued >= a.admission.MaxQueued {
		return 503
	}
	a.active++
	a.queued++
	a.signal()
	defer func() { a.queued--; a.signal() }()
	var timer *time.Timer
	var expired <-chan time.Time
	if a.admission.QueueTimeout > 0 {
		timer = time.NewTimer(a.admission.QueueTimeout)
		expired = timer.C
		defer timer.Stop()
	}
	for {
		changed := a.changed
		a.mu.Unlock()
		status := 0
		select {
		case <-ctx.Done():
			status = admissionContextStatus(ctx)
		case <-expired:
			status = 503
		case <-changed:
		}
		a.mu.Lock()
		if a.stopping {
			status = 503
		}
		if status == 0 && ctx.Err() != nil {
			status = admissionContextStatus(ctx)
		}
		if status != 0 {
			a.active--
			return status
		}
		if a.running < a.admission.MaxConcurrent {
			a.running++
			return 0
		}
	}
}
func (a *Application) releaseAdmission() {
	a.mu.Lock()
	a.active--
	a.running--
	a.signal()
	a.mu.Unlock()
}
