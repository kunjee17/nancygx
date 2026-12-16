---
governs:
  paths: ['application.go', 'request_lifecycle.go', 'application_test.go', 'admission.go', 'admission_test.go']
  shapes: [public-api, resource-ownership]
  verify: source
---

# Application and request lifetime

Build(ctx) creates an isolated Application, runs named startup hooks in registration
order, and publishes readiness only after success. Startup failure or panic runs
registered cleanup in reverse order and joins failures. Application.Context retains
startup values but has an independently owned cancellation lifetime. Startup hook
arguments retain the caller's startup cancellation/deadline. Configuration and routing
factories are compiled by registration and are not rerun by Build.

WithStartup, WithRequestStartup and WithRequestTeardown apply to the entire application.
Include imports their registrations in include order, including nested modules.
Names are case-sensitive valid IDs of at most 256 bytes, separate for each hook kind.
Replace methods retain slots. Before retains its existing module scope.

Nancy with application startup hooks returns 503 until explicitly built. Request-only
hooks work directly with Nancy. Application implements http.Handler and ConfigurationSource.
Run builds an application before opening the listener and closes it when serving ends.
Advanced hosts own http.Server and call Application.Shutdown separately.

Shutdown stops admission, drains active requests and in-progress startup, runs cleanup once in reverse order,
and cancels the runtime context. A canceled drain context cancels active request and startup
contexts and returns its cause without closing resources still in use; retry Shutdown
after callbacks finish. Close cancels first and waits for cooperative callbacks.
If shutdown wins during startup, Build returns a startup/closed error, skips later
hooks, and never publishes readiness. Startup retains the caller context values,
deadline and cancellation; successful Build leaves the runtime independent of it.
Never call blocking Shutdown/Close from an application's own handler or startup callback. User callbacks
must honor cancellation; cleanup is synchronous and never abandoned in a goroutine.

Valid requests receive startup hooks before routing and state. All normal outcomes
including 404, 405 and OPTIONS finalize the same execution Context.Response. Request
teardown runs in reverse order, followed by Context.DeferCleanup callbacks in LIFO
order, before the response is written. Cleanup failures are copied by CleanupErrors
and do not replace the response. Native http.ErrAbortHandler propagates after cleanup.
Malformed paths skip request startup. Original raw URI/query spelling survives callbacks.

Only explicitly registered cleanup is framework owned. Legacy WithState results,
overrides, Items and captured application objects remain user owned. Managed state and dependency factories explicitly register owned cleanup. Named global/module pipelines, standard middleware and safe error/status handling
are documented in pipelines.md.

Provenance: Nancy v2.0.0 dbdbe9428caea06c17d34a507c9216fe35abadc4,
NancyBootstrapperBase.Initialize / InitializeRequestPipelines, NancyEngine.HandleRequest /
InvokeRequestLifeCycle, and NancyContext.Dispose. Explicit cleanup registration and
retryable Go Shutdown deliberately replace implicit IDisposable container ownership.
Tests: TestApplicationStartupTransaction, TestApplicationShutdownOwnership,
TestLifecycleRegistrationAndInclude, TestRequestLifecyclePaths,
TestLifecycleFailuresAndRequestOrder, TestRequestLifecycleNativeAbort.

Cleanup receives the original request context, including its canceled state. The
framework promises invocation and ownership order. Callbacks must still release
resources when canceled, or derive an independent bounded budget (for example
with context.WithoutCancel); cancellation does not imply cleanup can be skipped.

Optional dependencies use exact generic type keys: ConfigureDependencies accepts
WithDependency[T](Singleton|PerRequest|Transient, factory, declaredTypes...) and
ReplaceDependency[T]. Build eagerly constructs singletons before user startup;
per-request instances are lazy and shared within that request, while transient
lookups construct each time. Resolve[T] accepts Application (singletons only),
Context, or constructor Scope. Scope also exposes ConfigurationSource, Context and
DeferCleanup. Factories can resolve only their declared edges. Graphs reject cycles,
missing local edges without a host adapter, and transitive singleton capture of
per-request dependencies. Factory failures retain their causes and cache per scope.

WithDependencyResolver accepts an optional host adapter returning a value, explicit
cleanup, found flag and error. The receiving application adapter governs Include;
module local bindings import atomically and duplicate type bindings are rejected.
Adapters are trusted to honor declared graphs and callback timing; the framework
cannot inspect an external container's hidden dependency graph. Host-owned values
return nil cleanup. Partial factory/host failures retain already registered cleanup.
No arbitrary io.Closer is automatically closed. Objects and closures are borrowed,
not deep-copied; callers synchronize mutable singleton state and join request jobs.

WithDependencyOverride[T] clones request metadata and supports explicit nil, including
missing-type test doubles. Overrides precede local factories and host fallback;
local errors never fall back. Overrides are caller owned and cannot reconstruct a
singleton's previously captured graph. nancytest.WithDependency applies the same
semantics to an immutable reusable RequestBuilder.

WithManagedState creates only the winning module state and registers its explicit
cleanup before returning a factory error. WithStateOverride skips both factory and
cleanup, including explicit nil. Later local WithState/WithManagedState replaces
only that module's factory. Managed callbacks may DeferCleanup while allocating so
panic/abort still releases already registered resources. Legacy WithState remains
caller owned. Nancy with dependencies or a host adapter returns 503 until Build.

## Admission and cooperative deadlines

Configure(WithConfig(AdmissionConfig{MaxConcurrent: 16, MaxQueued: 32,
QueueTimeout: time.Second, RequestTimeout: 5*time.Second})) enables optional bounds.
All zero defaults preserve unlimited execution with no framework deadline. Active
policies require Build; plain Nancy returns 503 until built. Policy belongs to the
receiving application; included child configuration cannot replace it.

MaxConcurrent bounds executing requests and MaxQueued bounds parked request goroutines.
Waiting uses context/events and bounded timers, without a FIFO guarantee. No request
startup hook or scope exists before admission. Full queues and queue timeout return
503, parent cancellation 408 and parent deadline 504. RequestTimeout includes queue
and execution. Shutdown immediately wakes queued work with 503 and drains running
work before singleton cleanup. A drain deadline cancels running contexts; retry after
cooperative callbacks finish. No lock surrounds user callbacks or HTTP writes.

Callbacks execute synchronously on their serving goroutine. They must honor
Request.Context cancellation, pass it to downstream services and join any jobs they
create. No detached timeout handler can keep using framework-owned resources after
the response. An intentional response remains authoritative after cancellation.
Only an unhandled error matching this request's cancellation cause maps to 408/504;
unrelated errors stay 500. Error/status handlers retain their ordinary response
customization contract. Native middleware after writing bytes retains net/http rules.

Ready reports lifecycle startup completion, not available capacity. Pending startup
can expose the Application to ordinary hooks, but Ready stays false and requests
receive 503 until Build completes. This is the Go equivalent of readiness/overload
ownership; it does not replicate Tower polling or executor preemption.
