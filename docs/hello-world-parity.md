# First executable slice: Nancy-style Go hello world

Reference: local `../nancyrx` hello-world/module/method/response tests, based on
[NancyRx e4a2589](https://github.com/kunjee17/NancyRx/tree/e4a2589f9b69fc197b54faba7e9e347a88d1b1cd).
The local Rust tree has unrelated uncommitted work and was only read.
Nancy reference: [v2.0.0 dbdbe942](https://github.com/NancyFx/Nancy/tree/dbdbe9428caea06c17d34a507c9216fe35abadc4).

This is a scoped regression map, not the complete feature-to-test manifest.

| Rust reference | Go evidence | Scope/adaptation |
| --- | --- | --- |
| `hello_world.rs`: root response, unknown path, unsupported method | `hello_world_test.go`: all three cases | Standard http.Handler boundary replaces Tower Service. Same status, content type, body and Allow contract. |
| `modules.rs`: independent modules and no rebasing | `TestIndependentModulesKeepTheirPrefixes` | Include preserves each module's absolute prefix. |
| `modules.rs`: explicit separators and query independence | `TestLiteralPathsAreExactAndQueriesDoNotAffectMatching` | Starts with the Rust strict-policy cases, not full Nancy default normalization. |
| `modules.rs`: closure state, no registration-time calls, clone isolation | `TestRegistrationDoesNotInvokeHandlersAndSnapshotsAreIsolated` | Returned immutable snapshots replace Rust clone-and-extend. |
| `modules.rs`: rejected requests, empty module | `TestRejectedRequestsDoNotInvokeHandlers` | No route handler is invoked for 404/405. |
| `modules.rs`: standard middleware | `TestStandardMiddlewareComposesWithModules` | Standard Go middleware replaces Tower response layers. |
| `modules.rs`: invalid/duplicate declarations | `TestInvalidDeclarationsFailBeforeServing` | Startup panics for unsupported declarations. Named, optional/default, greedy, composite and regex captures are supported; typed constraints, length/score ranking and predicates are implemented. See routing.md. |
| `responses.rs`: text/bytes/explicit response conversion | `TestResponseConversionSignatures`, `TestExplicitResponsesPreserveHeadersWithoutMutatingSharedResults` | Supported Go handler signatures are deliberately bounded; custom model conversion deferred. |
| `responses.rs`: fallible handlers and safe errors | `TestErrorsAndPanicsDoNotExposeSecrets` | Go errors map to empty 500. Recovery is scoped to the invoked handler, not detached goroutines or arbitrary outer middleware. |
| `responses.rs`: bodyless statuses and invalid metadata | `TestBodylessResponsesAndInvalidMetadata` | 204/205/304 checked; final informational response results rejected rather than treated as completed HTTP responses. |
| `methods.rs`: automatic and explicit HEAD | `TestHeadMapsToGetAndPreservesRepresentationMetadata`, `TestExplicitHeadIsConfigurableWithoutGetFallback` | Original request method preserved; byte length and empty body asserted in memory. |
| `methods.rs`: OPTIONS, declared method sets, disabled 405 | `TestOptionsAnd405AdvertiseDeclaredMethodsAcrossModules`, `TestExplicitOptionsAndDisabled405`, `TestCaptureMethodsDeduplicateAllowAndHonorHeadSelection` | Literal and named-capture paths checked; method sets deduplicated across matching patterns. |
| `methods.rs`: native HEAD | `TestNativeHTTPPreservesHelloWorldAndHeadSemantics` | Real loopback server checks GET and HEAD wire behavior. |
| `greetings.rs`: captures, Before, snapshots, shared state | `greetings_test.go`, `routing_fuzz_test.go`, `examples/composition/app_test.go` | Named captures, module guard, ordered/short-circuit hooks, isolation, concurrent state and encoding behavior ported. See the greetings comparison. |
| `service.rs`: readiness and transport service failures | Deferred | Go's Handler has no poll_ready or returned transport error; no invented one-to-one API. |

Nancy sources supporting this slice:

- [Return-value route registration](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/NancyModule.cs#L142).
- [HEAD and OPTIONS resolution](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/Routing/DefaultRouteResolver.cs).
- [HEAD response metadata](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/HeadResponse.cs).

## Ergonomics decision under review

Keep module-owned prefixes, ordinary closure dependencies and plain handler
returns. The API is implemented directly over standard Go HTTP; no router or
extractor API from another Go framework is adopted. Shared Go building blocks
remain welcome where they fit later requirements.

The first method-based API accepts a bounded set of handler function shapes,
validated at registration. This preserves a short hello world without requiring
reflection on each request. Changing to generic registration or adding a typed
adapter remains possible if real examples justify it. No macro or custom DSL is
required by this slice.

Every new feature should retain these tests. Add source/fixture links and Go test
targets when expanding this record; deliberately different behavior must be named.
Do not mark either research milestone issue complete from this subset.

## Verification recorded on 2026-12-16

- Go `go1.26.8 linux/amd64`; CGO enabled and a C compiler available.
- Task v3.55.0, run temporarily with `go run github.com/go-task/task/v3/cmd/task@v3.55.0 check`.
- Formatting, serial build, vet, in-memory/wire tests and race tests passed.
- Built `./examples/hello` and exercised the actual executable on loopback:
  GET 200 with exact hello body/type, HEAD 200 without a body, missing GET 404,
  and POST 405 with `Allow: GET`. The smoke-test process was stopped afterward.
- No Rust source files, GitHub issues or milestone statuses were changed.

| Nancy 2.0.0 source / fixtures | Go evidence | Adaptation |
| --- | --- | --- |
| [Response](https://github.com/NancyFx/Nancy/blob/v2.0.0/src/Nancy/Response.cs), [ToFullPath](https://github.com/NancyFx/Nancy/blob/v2.0.0/src/Nancy/Extensions/ContextExtensions.cs), [HttpLinkFixture](https://github.com/NancyFx/Nancy/blob/v2.0.0/test/Nancy.Tests/Unit/HttpLinkFixture.cs), [HttpLinkBuilderFixture](https://github.com/NancyFx/Nancy/blob/v2.0.0/test/Nancy.Tests/Unit/HttpLinkBuilderFixture.cs), [HttpLinkRelationFixture](https://github.com/NancyFx/Nancy/blob/v2.0.0/test/Nancy.Tests/Unit/HttpLinkRelationFixture.cs) | `TestResponseValidationAndConversion`, `TestExpandPathGolden`, `TestExpandPathRejectsUnsafeInput`, `TestLinkHeaderGoldenAndValidation` | Bounded fallible conversion with owned copies; explicit application base; strict escaping/control/traversal validation and quoted parameter escaping. See core.md. |

## Milestone01 module/catalog and service contracts

Nancy v2.0.0 pin dbdbe9428caea06c17d34a507c9216fe35abadc4:
[NancyModule](https://github.com/NancyFx/Nancy/blob/v2.0.0/src/Nancy/NancyModule.cs)
provides ModulePath, Routes and Before;
[INancyModuleCatalog](https://github.com/NancyFx/Nancy/blob/v2.0.0/src/Nancy/INancyModuleCatalog.cs)
resolves modules with request context;
[NancyEngine](https://github.com/NancyFx/Nancy/blob/v2.0.0/src/Nancy/NancyEngine.cs)
provides the host-independent request boundary. Go adapts type identity/scanning to
explicit IDs and ordinary exported factories; optional Catalog provides deterministic
registration. Request state is selected-module-only; full DI/lifecycle remains03.

Evidence: [module contracts](../module_test.go), [external catalogs](../catalog_test.go),
[fixture](../internal/corefixture/module.go), [native middleware](../examples/middleware/main.go).
Tests cover snapshot identity/copies, empty duplicate IDs, concurrent factory isolation,
errors/panics/abort, overrides, cancellation, middleware failure/short circuit, build
order/replacement and error causes. Synchronous completion is Go readiness.

Current route syntax evidence: `routing.md`, `routing_patterns_test.go`,
`routing_public_test.go`, `testdata/routing-syntax.json`. HTTP verb conveniences
and captured prefixes use the same dispatcher. Typed constraints and full
length/score/module/local ranking with predicates are implemented in milestone02;
see the milestone02 acceptance audit for the complete scoped evidence.


Tagged MatchResult.CompareTo and DefaultRouteResolver ranking/condition
behavior is covered by TestDirectMatchRanks, TestConditionalSelection,
TestOwnerTieRootFirst and TestPredicateErrorsAndIsolation. Source
RouteResolverTrie/RouteCache/StaticConfiguration behavior is adapted to immutable
Go application policy in TestRoutingPoliciesPublic, TestRoutingMethodConditionsAndCache,
TestPublicRoutingCallbacks and TestMatcherOwnershipAndValidation. Cross-module ties
have explicit stable root/include order; Go methods use exact case rather than
source OrdinalIgnoreCase. NancyPath is opt-in; default strict paths remain preserved.

Native/public host mounting evidence: `routing_mount_public_test.go`,
`TestMountedRoutingPublicAndNativeHTTP`, verifies http.StripPrefix with New(prefix),
independent includes, ExpandPath, strict/Nancy policy, captures, original metadata,
missing-prefix host404 and complete response status/body/header assertions.
