# Milestone02 acceptance audit

Scope is issues9–13 and76–80, read in full from `docs/superpowers/issue-specs/`.
Reference is Nancy v2.0.0 SHA `dbdbe9428caea06c17d34a507c9216fe35abadc4`;
source archive `/tmp/Nancy-2.0.0`. Inventory source/test URLs pin that exact SHA.
All other feature rows retain their existing status; no full Nancy parity claim.

The following maps each issue's acceptance criteria and required scenarios to
executable evidence. Refer to [routing.md](routing.md) for exact grammar, policy,
limits, culture and Go type contracts. Paths below are repository relative.

| Issue and criteria | Pinned source (under src/Nancy unless stated) | Executable evidence |
|---|---|---|
|9 method/path/handler, all seven verbs, independent prefixes,404/405/query, hello regression | NancyModule.cs; Routing/DefaultRouteResolver.cs | routing_public_test.go TestAllHTTPVerbConveniences; modules_test.go TestIndependentModulesKeepTheirPrefixes, TestLiteralPathsAreExactAndQueriesDoNotAffectMatching; methods_test.go TestNativeHTTPPreservesHelloWorldAndHeadSemantics |
|10 named/multiple captures, split/decode/Unicode/empty/escaped slash, original diagnostics, malformed URI, round trips | Routing/Trie/Nodes/CaptureNode.cs | greetings_test.go TestParametersAreDecodedOnceAfterRouteMatching; routing_patterns_test.go TestRoutingConcurrentCaptures; routing_extensions_public_test.go TestNancyCompositeOneDecode, TestNancyIgnoreCaseDecodesRequestOnce; FuzzCapturedPathRoundTrip; greetings_test.go TestMalformedEscapesAreRejectedOnNativeHTTPBoundary |
|11 provided/omitted/empty/default, prefix/following literal/capture, invalid declarations, golden selection | Routing/Trie/Nodes/OptionalCaptureNode.cs, CaptureNodeWithDefaultValue.cs | routing_patterns_test.go TestNancyRouteSyntaxFromTaggedFixtures, TestRoutingSyntaxGolden, TestRegexAndPatternValidation; routing_public_test.go TestCapturedModulePrefixes |
|12 greedy zero/one/many, suffix, preserved content, Unicode/separators and specificity | Routing/Trie/Nodes/GreedyCaptureNode.cs | routing_patterns_test.go TestGreedyCapturesRequireContentAndPreserveSuffix, TestNancyRouteSyntaxFromTaggedFixtures; routing_selection_test.go TestDirectMatchRanks, TestConditionalSelection |
|13 named/numbered/noncapture/mixed/whole remainder regex, startup syntax rejection and bounded hostile work | Routing/Trie/Nodes/RegExNode.cs, GreedyRegExCaptureNode.cs, CaptureNodeWithMultipleParameters.cs | routing_patterns_test.go TestRegexAndPatternValidation, TestRouteWorkBoundsBeforeHooks, TestNancyRouteSyntaxFromTaggedFixtures; FuzzCompositeCaptureRoundTrip |
|76 method/template/module/user metadata, matching/nonmatching/conflicts/prefixes, instrumentation without handlers | Routing/RouteDescription.cs, RouteMetadata.cs, RouteCache.cs; src/Nancy.Metadata.Modules/MetadataModule.cs, MetadataModuleRouteMetadataProvider.cs | routing_metadata_test.go TestRouteMetadataAndDescriptions, TestMetadataModulesFromTaggedFixtures, TestMetadataInvalidRegistrations, TestMetadataInterfaceKeysAndSnapshotIdentity, TestMetadataConflictAndExtensionViews; routing_metadata_public_test.go TestMetadataPublicInstrumentation |
|77 case/normalization/base paths, matcher/resolver with context pipeline, cache identity/config snapshots | RouteConfiguration.cs; Routing/IRouteResolver.cs, RouteCache.cs | routing_extensions_public_test.go TestRoutingPoliciesPublic, TestPublicRoutingCallbacks; routing_mount_public_test.go TestMountedRoutingPublicAndNativeHTTP; routing_selection_test.go TestRoutingMethodConditionsAndCache, TestConcurrentConfiguredApps, TestMatcherOwnershipAndValidation |
|78 automatic/explicit HEAD/status/header/body, OPTIONS/405 across modules, Allow sets | HeadResponse.cs; Routing/OptionsRoute.cs, MethodNotAllowedRoute.cs | methods_test.go TestHeadMapsToGetAndPreservesRepresentationMetadata, TestExplicitHeadIsConfigurableWithoutGetFallback, TestOptionsAnd405AdvertiseDeclaredMethodsAcrossModules, TestExplicitOptionsAndDisabled405 |
|79 length/score specificity, root-first stable module/local ties, predicates true/false/error, nonselected handler exclusion and diagnostics | Routing/DefaultRouteResolver.cs; test/Nancy.Tests/Unit/Routing/ConstraintNodeRouteScoringFixture.cs | routing_selection_test.go TestDirectMatchRanks, TestConditionalSelection, TestOwnerOrderingTransitiveAndSnapshots, TestRoutingConfigConflictAndCopies; routing_extensions_public_test.go TestNestedIncludePreservesOwnerDeclarationOrder, TestPredicateErrorsAndIsolation |
|80 full built-in inventory, parameterized typed custom constraints, overflow/culture/interval/Unicode/date boundaries | Routing/Constraints; test/Nancy.Tests/Unit/Routing | routing_constraints_test.go TestBuiltInRouteConstraintsFromTaggedFixtures, TestConstraintInventoryAndBoundaries, TestConstraintDeclarations, TestCustomConstraintSelectionSnapshotsAndErrors, TestConstrainedCompositePrefixAndConcurrency, TestDateFormats, TestDateExactnessAndOffsets, TestGUIDXVariableWidths; FuzzConstraintParsers |

Go adaptations: strict escaped structural paths remain the default. NancyPath and
IgnoreCase are explicit and one-pass; host mounting uses net/http StripPrefix.
RE2 syntax excludes .NET lookaround/backreferences and uses Go capture numbering.
No general .NET regex/culture emulation is claimed. Bounded memoized matching,
startup compilation and per-snapshot indexes replace the CLR trie/cache shape.
Root-first owner declaration order controls ties, including nested empty modules.
Decimal/GUID/Version preserve documented typed semantics; dates use deterministic
ISO and the documented custom token subset. Unformatted timestamps accept24-hour
16:01:02 as well as the earlier04:01:02 fixture. TestDateFormats now asserts full
calendar/time/nanoseconds and explicit offsets (instant equality alone is insufficient).
Empty constrained composites and optional/default interactions assert exact typed
RouteValues in TestEmptyConstrainedCompositeAndOptionalDefaults, against source
AlphaRouteSegmentConstraint (All permits empty) and CaptureNodeWithDefaultValue
(AdditionalParameters stores string defaults).

Metadata uses explicit module IDs and exact reflect.Type keys rather than CLR
namespace discovery. Optional provider Type preserves interface/base-key intent.
Factories compile once per matching route at attachment/new registration and again
on changed local identity; unknown names are dormant. Setters and getters reuse
immutable stores. Conflicting keys fail startup. Framework containers are owned,
while arbitrary metadata objects remain caller-owned. No return-type negotiation
metadata, hidden dependency, runtime toolchain download, or general deep copy.

## Earlier local verification (historical; superseded below)

All shell commands use rtk. Installed `/usr/bin/go` is1.26.8; exact shared gate:

```
rtk proxy env PATH=/usr/bin:/bin:/usr/local/bin GOTOOLCHAIN=local GOCACHE=/tmp/nancygx-go-build-cache GOMODCACHE=/tmp/nancygx-go-tool-mod-cache GOPATH=/tmp/nancygx-go-tools sh scripts/quality/check.sh
```

The unchanged serial script runs formatter self-test/check, generator stale check,
parity verifier, build/vet/test/race for `.`, `research/http`, `research/support`,
`research.tmp`, captured-path fuzzing, race coverage and pinned go-crap v0.5.1
threshold30 with pessimistic missing coverage for each module. Native HTTP listeners
and cached quality-tool metadata required authorized sandbox escalation. The
formatter self-test deliberately prints formatter-failed/unformatted.go; exit0
confirms rejection works. No exclusions or thresholds were weakened.

Initial metadata test compile failed on absent Named/Description/WithMetadata APIs.
Initial strengthened TestDateFormats failed for16:01:02; changing the default
layout from03 to15 made the full time assertions pass. Full gate results and final
counts are appended after the final snapshot verification below. Local evidence
does not replace root independent review or latest-patch CI/merge verification.

Final shared gate exited0: all four modules built, vetted and passed ordinary/race
suites; generated output and inventory checks passed. Fuzz baseline54/54,
5805 executions,1 new interesting input, PASS in4.014s. Coverage-backed CRAP:

| Module | Production functions | Exceeded30 | Average CRAP |
|---|---:|---:|---:|
| root |227|0|5.95258881061164|
| research/http |28|0|1.9846540178571428|
| research/support |2|0|19.834500000000002|
| research.tmp |0|0|0|

Root package contribution under whole-root coverpkg was68.9%; that is not a claim
of per-package standalone coverage. Public example built in the full gate.
Afterward, one test-only addition TestMetadataInspectionDoesNotInvokePipeline
passed focused `go test -race . -run '^TestMetadataInspectionDoesNotInvokePipeline$'
-count=1`; no production changes followed the full gate. It asserts factory counts,
no handler/state/hook execution during inspection/config setters, and caller-object
ownership. `go run ./cmd/parity --root . --source-tree /tmp/Nancy-2.0.0` exited0.
Manifest generation/check and `rtk git diff --check` passed. No runtime dependency,
quality suppression, gate change or threshold relaxation was introduced.

Remaining delivery gates belong to root: independent Task4 and whole-branch review,
latest-patch CI, tested-head merge and issue/milestone closure. General lifecycle,
negotiation, DI and all other inventory backlog remain outside02. No identified
unimplemented criterion remains within the documented Go routing contract.

Review fix1: TestAnonymousNestedIncludeModuleViews reproduced the anonymous
same-prefix/nested Include startup panic before correction. Include now validates
all incoming descriptors before extending its catalogs; exact ordered ownership,
empty module, Clone/reinclude and input-isolation assertions pass. The same full
serial command above reran and exited0 after the correction: all4 modules and all
checks passed. Fuzz55/55 seeds,1069 executions,0 new interesting inputs, PASS4.014s.
Current CRAP root227 functions average5.947041412993758; other module counts and
averages unchanged; all0 exceeded30. Root coverpkg contribution69.0%. Manifest
check and whitespace check passed. This supersedes the earlier root average/fuzz
results and includes all previously added tests in the shared gate.


## Final review fixes and current local verification

The final review identified composite literal normalization, returned callback aborts,
and stale public precedence prose. All three are corrected. Composite literal
fragments select their policy representation before regex quoting; no assembled
regex is decoded. Pinned RouteCache/DefaultRouteSegmentExtractor/LiteralNode treat
route declarations as path data, while DefaultRouteResolver decodes requests.
Consequently declaration `+` stays literal, request raw `+` becomes space under
NancyPath, and request `%2B` matches declaration plus. This also corrects the prior
pure-literal plus bug; strict escaped-byte behavior remains covered.

`TestFinalLiteralPolicy` verifies raw/escaped parentheses, plus in declarations and
captures, brackets/caret/dollar/pipe, exact names/counts/typed int32, raw URI,
both IgnoreCase settings and policy configuration before/after registration.
`TestFinalRoutingCallbackFailures` verifies exact returned and panicked aborts from
matcher/resolver/predicate, matcher OPTIONS/Allow paths, and ordinary/wrapped errors
and ordinary panics as empty500 before state/hooks/handlers. Existing validation,
work-bound, strict parenthesis/percent-origin and once-decoded Unicode tests pass.

The unchanged shared serial gate above reran after all production/test changes and
exited0. All four modules built, vetted, passed ordinary/race tests and race coverage;
formatter, generator and parity checks passed. Fuzz55 seeds/6832 executions/0 new
interesting inputs passed in4.018s. Root coverpkg contribution69.3%.

| Module | Production functions | Exceeded30 | Average CRAP |
|---|---:|---:|---:|
| root |228|0|5.947208249984635|
| research/http |28|0|1.9846540178571428|
| research/support |2|0|19.834500000000002|
| research.tmp |0|0|0|

Raw gate stdout/stderr and exit status are retained in the internal final-fix-gate
log/exit artifacts. No dependencies, toolchains, quality exclusions or thresholds
changed. Focused rereview, latest-patch CI and tested-head merge remain delivery
requirements; local uncommitted evidence does not establish those outcomes.
