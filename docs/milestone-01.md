# Milestone01 acceptance audit

Reference: Nancy v2.0.0, commit `dbdbe9428caea06c17d34a507c9216fe35abadc4`.
This audit covers #84, #4–8 and #15 only. Their scoped Go contracts are
implemented; release completion still requires independent review, latest-patch
CI and merge. Historical issue bodies retain Rust vocabulary and prototype test
counts; the adaptations below and current executable evidence define the Go work.

## Criterion evidence

Each numbered entry follows the issue's scope criteria and required scenarios in
order. Named tests are real behavioral tests except the explicitly structural
inventory contracts. All referenced test files live at repository root unless a
path is given.

### #84 — reference and inventory

1. Pin and inventory: `docs/reference/nancy-v2.json`, `tagged-tree.json` and
   `tagged-projects.txt` record the exact commit, all19 source/18 test projects and
   81 families. `internal/parity` Verify checks complete project-file coverage.
2. Retained/removed scope: `docs/research/parity.md` reconciles retained 1.x
   features, ClaimsPrincipal replacing IUserIdentity, removed Token package and
   retained StaticConfiguration against the tagged tree.
3. Behavior, equivalents, ownership and wiki reconciliation: each JSON row has
   contract, sources, upstream fixtures, owner, issue, Go target and notes;
   `docs/core.md` records explicit dynamic-value, URL and Link adaptations.
4. Every row has `TestFeatureInventory/<stableID>` in
   `internal/parity/inventory_test.go`, structural specification evidence distinct
   from each future behavioral target. No planned runtime behavior is claimed.
5. Golden success/rejection/failure: `TestCoreHTTPGolden` and
   `testdata/core-http.json` compare complete status/header/body outcomes.
6. `internal/parity` verifier mutation tests and project snapshots validate all
   shipped packages without depending on incomplete wiki pages. Offline source
   audit validates paths; it does not authenticate an extracted archive.

### #4 — application boundary

1. Small builder/service: `nancy.go` implements immutable `Nancy` and
   `http.Handler`; `TestRootReturnsHelloWorldThroughHTTPHandler` dispatches without
   sockets and preserves `examples/hello`.
2. Dispatch independent of hosting: `ServeHTTP` versus `Run`; native behavior is
   covered by `TestNativeHTTPPreservesHelloWorldAndHeadSemantics`.
3. Cloning/readiness/failures/concurrency: `TestGoServiceBoundaryAndMiddlewareFailures`,
   `TestModuleIdentitySnapshotsAndCatalogCopies`,
   `TestContextAndConcurrentApplicationReuse` and
   `TestContextPreservesStandardCancellation` exercise clones, immediate readiness,
   middleware short circuits/failures, concurrent reuse and cancellation.
4. `examples/middleware/main.go` is an ordinary executable net/http wrapper;
   `TestStandardMiddlewareComposesWithModules` covers its composition boundary.
   There is no Tower polling or Send/Sync marker: successful synchronous startup
   means ready; shared captures require caller synchronization. Middleware owns
   its own failures; runtime errors/panics become safe500 except ErrAbortHandler.

### #5 — request context and values

1. Metadata, route, response, extensions: `context.go`, `nancy.go` and
   `TestRequestContextConcurrentIsolation` verify selected metadata, independent
   Items and copied final Response (nil during execution).
2. Missing/null/conversion/multivalue: `values.go`,
   `TestValuesDistinguishPresenceAndMultiplicity`,
   `TestValueConversionsRejectInvalidAndOverflow` and
   `TestPrimitiveConversionBoundaries` cover absent, null, empty, malformed,
   repeated, Unicode, numeric range and unsupported conversions with safe errors.
3. Raw/decoded ownership and no double decoding:
   `TestQueryErrorsAndRawURLPreservation`, `TestQueryFallbackAndOwnership` and
   `TestMalformedQueryDoesNotReadBody` cover `%252F`, plus, malformed escaping,
   invalid UTF-8, fallback and independent maps without body reads.
4. Concurrent extension isolation: `TestRequestContextConcurrentIsolation`;
   capture isolation/roundtrip: `TestCapturedParametersAreIsolatedAcrossConcurrentRequests`
   and `FuzzCapturedPathRoundTrip`. Explicit checked Go conversion replaces
   implicit .NET coercion. General model binding remains milestone04.

### #6 — responses, paths and links

1. Text/bytes/status/explicit results: `response.go`,
   `TestResponseConversionSignatures`, `TestResponseValidationAndConversion` and
   executable `ExampleToResponse` cover fallible bounded conversion and ownership.
2. Exact metadata/bytes/repetitions: `TestExplicitResponsesPreserveHeadersWithoutMutatingSharedResults`,
   `TestBodylessResponsesAndInvalidMetadata` and `TestCoreHTTPGolden` cover repeated
   headers, invalid metadata, content types and bodyless204/205/304/HEAD.
3. Base-aware expansion and Link goldens: `url.go`, `link.go`,
   `TestExpandPathGolden`, `TestExpandPathRejectsUnsafeInput`,
   `TestLinkHeaderGoldenAndValidation`, `TestOpaqueURLPolicy` and
   `TestOpaqueLinkPolicy` cover root/base/relative references, single escaping,
   sorted parameters, duplicates, controls, opaque URIs and unsafe paths.
   `docs/core.md` documents deliberate URI validation and serializer tightening.

### #7 — public in-memory tests

1. `nancytest/client.go` supplies immutable request builders and public assertions
   against any http.Handler; no listener or alternate dispatcher is introduced.
2. `TestRequestInputsReachHandler` compares ordered repeated headers, complete
   Cookie lines, parsed cookie names/values, exact bytes/query/URI, TLS, context
   and cancellation. Mutated inputs and repeated dispatch test ownership.
3. `TestBuilderRejectsInvalidRequests`, `TestNilHandlersRejected`,
   `TestAssertionsReportMismatches`, `TestPanicPropagates` and
   `TestRawRequestEscapeHatch` cover invalid/error behavior and raw access.
4. `TestStateOverridesConcurrent` covers explicit nil, bypassed factories,
   immutable override maps and concurrent reuse. `TestCoreHTTPGolden` covers
   success,404,405,400,403,HEAD and safe500 through the complete application.
5. Executable external-package `nancytest_test.ExampleClient` uses public APIs
   only; `docs/testing.md` documents recorder versus native wire limitations.

### #8 — identity, state and catalog

1. `module.go`, `catalog.go`, `TestModuleIdentitySnapshotsAndCatalogCopies`,
   `TestRequestStateFactoryIsolation` and `TestStateErrorsOverridesAndOrdering`
   cover identity/prefix/route inspection, factory order, per-request state,
   explicit nil overrides, errors/panics and404/405 bypass.
2. Explicit registration replaces assembly scanning. Catalog replacements retain
   slots; `TestCatalogExternalOrderAndCauses` uses exported factories/extensions
   in `internal/corefixture` and checks deterministic order and preserved causes.
3. `TestModuleValidationAndLocalOwnership`, `TestCatalogDeclarationValidation`
   and `TestNestedModuleLocalUpdatesEarlierAndFuture` cover invalid/duplicate IDs,
   shared prefixes, independent included ownership and nested snapshots.
4. Factory execution occurs once per Build for surviving registrations; replaced
   factories never run. Mutable request factories allocate independent objects
   under concurrent requests. Captured application objects remain caller-owned;
   full DI disposal/startup/shutdown is milestone03, as documented in `core.md`.

### #15 — ergonomic builder and optional generation

1. `New(prefix)` accepts ordinary bounded synchronous handlers. Status is explicit
   `Status(code)` rather than arbitrary integers; owned Go strings need no separate
   borrowed/owned signatures. `responses_test.go` covers all supported results.
2. Independent Include/prefix/Before semantics: `modules_test.go`,
   `greetings_test.go` and shared `internal/exampletest.Greetings` cover both
   examples, ordered short circuits, shared atomic state and open stats.
3. Named capture UTF-8/one-pass/literal/rejection criteria:
   `TestParametersAreDecodedOnceAfterRouteMatching`,
   `TestInvalidEncodingIsRejectedBeforeHooksAndHandlers`,
   `TestLiteralRoutesWinAndParametersNeverLeak` and native malformed-path tests.
4. Go's optional comment generator replaces Rust macros/Cargo features. Runtime
   users do not import it; ordinary builds use checked-in output. Both styles
   share one dispatcher and can be mixed. `TestGeneratedWrappersCompileAndExecuteSupportedSignatures`
   generates a downstream module with local replace/import alias n, compiles and
   executes all supported signatures, identity/state overrides, typed Param,
   context Items, response conversion, path/Link helpers and a plain module.
5. `TestInvalidDeclarationsHaveSourceDiagnostics`, deterministic generation/source
   order tests and CLI tests cover invalid syntax/signatures, source diagnostics,
   stale nonmutating -check and user-file protection. Shared greetings tests include
   real native HTTP. `docs/generator.md` and comparison docs explain syntax.
6. Shared gates/CI replace Cargo feature configurations, doctests and Clippy with
   builder/generated package builds, executable Go examples, vet, race/fuzz and
   unchanged coverage-backed CRAP30. Latest-patch CI and merge remain release
   gates owned by the parent delivery workflow; historical Rust test counts are
   not Go acceptance quotas.

## Shared definition of done and limits

Success, invalid input, failure and boundary regressions are named above; parser,
query and shared-state behavior includes fuzz/adversarial/concurrent evidence.
Public APIs and executable examples are documented in README, core/testing and
generator guides. Seven scoped rows are implemented, six other rows partial and
68 planned. No other family is promoted. Bind, full routing/pipelines, DI lifetime,
streaming, security and optional hosts remain future work. No source archive
attestation or complete Nancy runtime parity is claimed.

## Local validation record

The full shared serial gate passed with installed `/usr/bin/go` version1.26.8,
without installing or downloading a toolchain:

```sh
rtk proxy env PATH=/usr/bin:/bin:/usr/local/bin GOTOOLCHAIN=local GOCACHE=/tmp/nancygx-go-build-cache GOMODCACHE=/tmp/nancygx-go-tool-mod-cache GOPATH=/tmp/nancygx-go-tools sh scripts/quality/check.sh
```

The command exited0 with authorized sandbox escalation for native loopback HTTP
listeners and quality-tool metadata access. Formatting and its negative-case
regression, generated-output freshness, structural parity, build/vet/test/race
in all four modules, capture fuzzing and coverage-backed CRAP30 passed.
Per-module measured function counts were root150, research/http28,
research/support2 and research.tmp0; each reported exceeded0. The test-only
research.tmp module has no production functions. Production remained included
and the threshold remained30.

Independent Task5 and whole-branch review, supported-line latest-patch CI and
exact-tested-head merge remain required before milestone closure. This local
validation record does not claim pending CI or release gates have passed.
