# Milestone 03: lifecycle, configuration and composition

The runtime retains one request execution engine and one Application lifetime owner.
Nancy v2.0.0 provenance is pinned to dbdbe9428caea06c17d34a507c9216fe35abadc4;
source/test links remain in reference/nancy-v2.json. The Go adaptation uses ordinary
synchronous callbacks on HTTP serving goroutines with context cancellation, explicit
cleanup ownership and net/http middleware. It adds no executor or container dependency.

| Issue and complete contract | Executable acceptance evidence |
| --- | --- |
| #75 typed immutable categories, overrides/default providers; validation, missing/duplicate behavior; independent applications | configuration_test.go, configuration_external_test.go; TestBuiltinLiteralDefaults, TestPendingAndBuiltinProviderOrder |
| #74 initialization/startup/request/teardown ordering; caches compiled once; startup rollback and disposal | application_test.go: TestApplicationStartupTransaction, TestRequestLifecyclePaths, TestApplicationShutdownOwnership; catalog_test.go; TestAdmissionPendingStartupReadiness |
| #73 singleton/request/transient identity; module factories/overrides; optional host resolver; errors, drop order and concurrency | dependency_test.go: TestDependencyLifetimesPublic, TestDependencyRequestsConcurrent, TestDependencyFactoryFailures, TestDependencyOverridesAndHostResolver, TestManagedModuleState, TestDependencyRetainedApplicationScopeClosed |
| #72 named ordered insertion/removal/replacement; before short circuit, after mutation and error responses; static/404/405 trace | pipeline_test.go, pipeline_execution_test.go: TestPipelineTrace, TestPipelineHaltAndErrors; pipeline_edges_test.go: TestPipelineOperationsBoundaries |
| #71 module hooks/middleware ordering and isolation; errors and short circuits; ordinary HTTP composition | TestPipelineMiddlewareOwnership, TestPipelineNativeCapabilities, TestPipelineUnselectedAndHostBypass, TestPipelineCandidateItemsAndRoutingFailure |
| #70 custom status/error pages; bounded error recursion, cause/stage reporting, safe production responses and opt-in error details | TestPipelineStatusBounded, TestPipelineModuleRecoveryAndFallback, TestPipelineDevelopmentPanicRedaction, TestPublicPipelineErrorContract; pipeline public/native regressions |
| #69 same callback contracts for cancellable hooks/routes; downstream context, readiness, overload and cleanup ownership | admission_test.go; TestApplicationRuntimeIndependentAndCancellation, TestRequestCleanupOriginalCanceledContext, TestDependencyRequestsConcurrent, TestPipelineCancellationAndBuildClosureIsolation |

Validation occurs during immutable registration, before Build can accept requests.
Catalog/configuration/metadata factories are not repeated by Build. Constructors
prewarm singleton state once per built Application. Request scope is lazy and is
released with request cleanup, including errors and native aborts. Explicit cleanup
replaces implicit IDisposable destruction; legacy captured values remain caller owned.

AdmissionConfig provides optional bounded execution and queue waiting. QueueTimeout
returns 503. RequestTimeout includes queue time, reaches Request.Context, and relies
on cooperative callbacks. Queued parent cancellation/deadline maps to 408/504. An
unhandled admitted error matching the request cause has the same fallback; intentional
responses and custom error handlers retain authority. Bare zero policy remains
unlimited. Build readiness and shutdown drain semantics replace Tower polling;
there is no promise of executor preemption or strict FIFO fairness. See lifecycle.md.

JSON, XML, views and diagnostics currently have configuration storage contracts only.
Body binding, serializer/view rendering, diagnostics UI and full request tracing are
future milestone work. Existing callback failures share the safe error contract;
this does not claim unimplemented adapters. TracingConfig currently controls only
explicit development error details. Future feature-family statuses remain unchanged.

Run `go run ./examples/lifecycle` and request http://localhost:8080/ for a native
bounded host with startup/request cleanup. Advanced hosts call Shutdown with a drain
context before releasing application resources; a timed out drain may be retried.

The shared serial acceptance command is `sh scripts/quality/check.sh`: formatter
selftests/check, generator and parity freshness, all four modules' build/vet/test/race,
capture fuzz smoke, and coverage-backed pinned go-crap v0.5.1 at threshold 30.
Shipping review, exact-head CI, merge, issue closure and branch cleanup are controller
steps after local implementation acceptance.
