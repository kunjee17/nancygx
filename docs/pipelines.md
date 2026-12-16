---
governs:
  paths: ['pipeline.go', 'pipeline_execution.go', 'execution_error.go', 'module_middleware.go', 'pipeline*_test.go', 'testdata/pipeline-release/**']
  shapes: [public-api, lifecycle-order, error-contract]
  verify: source
---

# Pipelines, middleware and errors

Pipeline[T] is an immutable ordered named collection of BeforeHandler, AfterHandler
or ErrorHandler. Its zero value is ready to use. Add moves an existing name to the
end, Prepend to the beginning. InsertBefore/InsertAfter remove the moving item before
finding the anchor; a missing anchor means beginning/end respectively. Self anchors
therefore have the same missing-anchor behavior. Replace requires an existing name
and retains its slot; Remove of a missing/empty name is harmless. Registration names
are case sensitive valid UTF-8 IDs without spaces or controls, at most 256 bytes.
Invalid names and nil callbacks panic during registration. No internal slice escapes.

WithApplicationPipelines replaces global pipelines. Include imports global items
in registration order with Add move-by-name semantics. WithModulePipelines replaces
only local module pipelines, including earlier routes. Included module pipelines
stay independent. Legacy Before retains its signature and precedes named module Before.

Successful execution order is host middleware before, request startup, application
Before, routing, module middleware before, selected state, legacy Before, module
Before, handler, module After, application After, status handlers, reverse request
teardown, LIFO cleanup, final write, module middleware after, host middleware after.
404/405/automatic OPTIONS skip all selected module work but run global hooks/status.
Originally invalid paths return 400 before user callbacks. Global Before may rewrite
Request method/URL before matching; rewritten paths are validated and RawURI/RawQuery
retain original spelling. Routing candidates copy Items; rejected candidates cannot
change the winning execution's map. The accepted Context pointer is retained.

A global Before response skips selection/module work and still runs global After.
A module Before response still runs module After and global After. Startup, routing
and global Before failures go directly to global OnError without global After.
State/handler/module hook failures first try module OnError; a responding module
recovery resumes global After. A declined/failed module recovery goes to global
OnError without global After. Global After failures go to global OnError. Error
handlers run in order, nil declines, first response wins. Failure never reenters
an error pipeline. Response normalization has at most one global recovery attempt;
invalid recovery is an empty safe 500. Status handler failures are terminal safe 500.

ExecutionError exposes Stage and Cause with Error/Unwrap, preserving errors.Is/As.
Context.ExecutionError returns a copy of the last failure, including handled failures.
Explicit binding/rendering adapters return ExecutionError using StageBinding or
StageRendering through existing handler signatures. Request dependency failures use
StageDependency. Native http.ErrAbortHandler propagates through callbacks and teardown;
all cleanup still runs before propagation and before framework bytes.

WithStatusCodeHandler registers an application handler, ReplaceStatusCodeHandler
requires an existing name, RemoveStatusCodeHandler removes it. Include imports this
strict named registry. A handler reads normalized Context.Response.StatusCode and
returns nil to decline. The first responding handler wins, with one pass only.
Default 404/405 bodies and intentional response bodies are preserved; unhandled error
500 bodies are empty. Development details require both TracingConfig.Enabled and
DisplayErrorTraces and use plain UTF-8 text. This policy is independent of compiler
flags; it supplies no tracing dashboard or source diagnostics.

Use accepts standard func(http.Handler)http.Handler module middleware, first argument
outermost. It applies after selection and before state, through framework final write.
The actual caller writer reaches next: Flush/Hijack/Pusher/ResponseController depend
on that writer and ordinary caller wrappers. No recorder or synthetic capabilities
are introduced. Middleware may pass request context values/cancellation to next;
Context.Request and dependency Scope.Context observe them without rerouting.
Native middleware short circuits skip inner state/After/status but outer request
teardown and cleanup complete once. Native middleware panics retain net/http ownership.
Host middleware may serve static content before Nancy; this is ordinary middleware
composition, not a framework static-content engine.

Use compiles its bare chain once per local chain update; route/config inspection and
requests do not reconstruct middleware. Build reconstructs a separate chain per
module per application, isolating constructor-owned closure state. Other immutable
clones share compiled bare chains and borrowed caller objects. A request-local next
bridge uses request context, never a shared mutable dispatch callback. Build-time
constructor failure rolls back already owned startup resources.

Provenance: Nancy v2.0.0 dbdbe9428caea06c17d34a507c9216fe35abadc4,
NamedPipelineBase and its fixture, NancyEngine/Fixture,
Routing.DefaultRequestDispatcher/Fixture, ErrorHandling.DefaultStatusCodeHandler/Fixture.
Go deliberately corrects moving-item anchor index shifts, requires named registrations,
uses synchronous typed callbacks and native HTTP middleware, preserves earlier default
bodies, requires both trace flags, and bounds error/status recovery. No new reflective
handler arities are introduced.

Evidence: TestPipelineTrace, TestPipelineHaltAndErrors, TestPipelineStatusBounded,
TestPipelineMiddlewareOwnership, TestPipelineRewriteAndIsolation,
TestPipelineOperationsBoundaries, TestPipelineModuleRecoveryAndFallback,
TestPipelineNormalizationAndTracePolicy, TestPipelineAbortAndNativePanicCleanup,
TestPublicPipelineErrorContract and testdata/pipeline-release/main.go.

AdmissionConfig uses the same typed configuration snapshot. Application owns bounded
event-driven admission and cooperative deadlines; see [lifecycle.md](lifecycle.md).
