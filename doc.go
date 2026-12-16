// Package nancygx explores a Nancy-style module API over Go's net/http.
//
// Modules are immutable snapshots: each registration returns a new module, so
// keep the result of Get, Handle, Include and configuration calls. A completed
// module implements http.Handler and may serve concurrent requests. Captured
// application state must itself be safe for concurrent use.
//
// This slice supports literal and named-capture routes, module Before hooks and
// materialized responses. Context Items and factory-created ModuleState are
// request-owned; dependencies captured by handlers remain caller-owned.
// Param[T], Query[T] and Convert[T] provide checked bounded conversion.
// ToResponse, ExpandPath and LinkHeader expose fallible response helpers.
// The separate nancytest package offers in-memory public application tests.
// This package remains standard-library-only with one HTTP dispatcher.
//
// It is not yet complete Nancy 2.x routing or pipelines.
package nancygx
