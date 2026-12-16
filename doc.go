// Package nancygx explores a Nancy-style module API over Go's net/http.
//
// Modules are immutable snapshots: each registration returns a new module, so
// keep the result of Get, Handle, Include and configuration calls. A completed
// module implements http.Handler and may serve concurrent requests. Captured
// application state must itself be safe for concurrent use.
//
// This slice supports literal and named-capture routes, module Before hooks and
// materialized responses. It is not yet complete Nancy 2.x routing or pipelines.
package nancygx
