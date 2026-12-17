# Nancy 2.0.0 parity inventory

The reference is NancyFx/Nancy tag `v2.0.0`, commit
`dbdbe9428caea06c17d34a507c9216fe35abadc4`. The machine-readable
[manifest](../reference/nancy-v2.json) inventories 19 shipped source projects,
18 test projects and 81 behavior families. Inventory completeness does not mean
implementation completeness. Twenty-four families meet their scoped Go acceptance
criteria and 57 remain planned. Milestones 01–03 cover the implemented core,
routing and lifecycle families; see [milestone 01](../milestone-01.md),
[milestone 02](../milestone-02.md) and [milestone 03](../milestone-03.md).
Configuration storage does not claim JSON/XML/view adapters, diagnostics UI or
full tracing. Binding, future hosting and security families retain planned status.

The sibling NancyRx manifest supplied source provenance and behavior-family names
only. Its implementation statuses, Rust tests and commands are not Go evidence.
Go issue numbers were mapped from the original NancyRx issue links in each Go
issue body, rather than assuming equal numbering. Issues #83, #82, #81 and #14
supply additional Go ergonomics, workflow, legacy SSVE and Tera-role ownership.
Titles copied into Go issues may retain historical ecosystem names; they identify
research roles, not selected Go dependencies.

## Evidence and verification

[tagged-tree.json](../reference/tagged-tree.json) is a path-only projection of the
complete GitHub recursive tree response at the pinned SHA (`truncated=false`).
[tagged-projects.txt](../reference/tagged-projects.txt) separately lists all 37
project files found in the extracted tagged source tree. Source and test links in
each manifest row resolve against that snapshot. Every behavior family now has explicitly selected fixture anchors. They were
reviewed by behavior rather than generated from project-name prefixes. The
`upstream_test_gap` field records adjacent-only evidence, missing dedicated
fixtures and Go-only acceptance work. These are upstream specification anchors,
not claims that a Go implementation passes those fixtures.

Run from the repository root:

```sh
go run ./cmd/parity
go run ./cmd/parity --source-tree /tmp/Nancy-2.0.0
go test ./internal/parity ./cmd/parity
```

`--root` selects another repository root. Exit 0 means valid inventory structure;
exit 1 reports invalid data or inaccessible evidence. The optional offline source
audit checks referenced source/test/project paths against an extracted source tree.
It does not authenticate that tree or download anything. The ordinary check needs
only the repository and Go standard library; no Python or network is required.
The verifier checks pinned SHA/tag, exact tagged project-file coverage, unique IDs,
nonempty ownership, valid issue ranges/statuses, pinned links, safe relative paths,
and named Go test declarations for implemented/partial rows. Test identity follows
the Go discovery rule: `Test` alone or a following Unicode character that is not
lowercase. Generic declarations are rejected; the parameter must resolve through
an actual `testing` import, including an explicit import alias. It does not
execute those tests; run the package tests separately. Source authenticity rests on
the reviewed pinned snapshot; this is not a cryptographic attestation of an archive.

## Ownership and updates

Each row has a stable ID, responsible area (`owner`), Go issue number, source and
upstream test anchors, contract/scenario descriptions and a named target.
`planned` targets describe future test identities and are not executable evidence.
`partial` means the named test executes a subset described by `notes`; the rest of
the linked issue remains open. `implemented` requires all row contracts and
scenarios plus a passing executable target. `adaptation` records a deliberate Go
behavior difference and its issue; `excluded` requires explicit tagged-tree
absence/removal evidence and a rationale. Neither status means implementation.

When implementing a behavior, add meaningful success, rejection, failure and
boundary tests, replace the planned target with its actual `_test.go` path and
`Test…` identity, explain remaining gaps, and update status in the same change.
Reviewers must run the target and assess its semantic coverage: declaration
validation alone cannot prove behavioral parity. Never map all families to one
smoke test or promote status just because a research prototype exists. Baseline
production subsets use existing named tests; external research experiments do not
promote production parity.

When changing the reference version, regenerate both snapshots from a complete
pinned tree, reconcile every project and family, inspect source/test differences,
and update the verifier pin deliberately. Do not hand-delete optional engines,
hosts, validation or authentication packages to make checks pass. Keep all Go
issue links current and preserve IDs where the contract remains the same.

## Retained and removed behavior

Retained 1.x behavior remains in scope whenever it appears in the 2.0.0 tree.
In particular, Basic, Forms, Stateless, sessions, CSRF, SSVE, other shipped view
engines, metadata and optional hosts are represented. SSVE native Go template
adaptation and optional exact legacy syntax compatibility have separate owners.
The Razor/Spark/Tera roles remain research choices, not binary CLR compatibility.

`src/Nancy/StaticConfiguration.cs` still declares `StaticConfiguration` in the
pinned release. Do not exclude that class wholesale. Configuration migration must
compare individual retained members with `src/Nancy/Configuration` behavior.

The complete tagged-tree snapshot has neither an `IUserIdentity` source file nor
an `Authentication.Token` package/project. The positive replacement evidence is
`src/Nancy/NancyContext.cs:78`, where `CurrentUser` is `ClaimsPrincipal`, plus
`src/Nancy/Security/ClaimsPrincipalExtensions.cs` and its
`test/Nancy.Tests/Unit/Security/ClaimsPrincipalExtensionsFixture.cs` fixture.
These pre-2.x API/package identities are excluded; claims identity and retained
authentication behavior remain planned. The stale `IUserIdentity` XML comment in
ClaimsPrincipalExtensions is not evidence that the old API exists. Binary .NET
host/assembly compatibility is a deliberate platform adaptation; the shipped
host projects and observable translation contracts remain inventoried.

## Representative acceptance scenarios

| Family | Success | Rejection/failure | Boundary |
| --- | --- | --- | --- |
| routing/captures | GET captured path yields decoded value | malformed escape rejected before hooks | encoded slash decoded once; literal precedence |
| methods | HEAD retains GET representation metadata without a body | unsupported verb returns configured 405/Allow | explicit HEAD/OPTIONS override automatic behavior |
| response | explicit status, headers and body survive conversion | handler error produces safe 500 | bodyless status drops body; shared headers isolated |
| authentication | valid Basic/Forms/Stateless principal reaches route | invalid credentials rejected without secret leakage | expiry, redirects and absent credentials |
| binding | valid model from each supported representation | malformed or oversized input rejected | duplicate names, empty values, stream limits |
| views/static | selected view renders escaped model or safe file | missing view/path traversal fails safely | embedded assets, cache and culture fallback |

The latter three rows describe future acceptance work, not current coverage.
Family-specific scenarios remain in the manifest and linked Go issues. The
release audit must assess semantic breadth beyond this structural verifier.


Imported behavior prose was audited in review round 1. Unreviewed sibling-specific
adaptations and deployment results were removed. Pending adaptations are goals
owned by Go issues, not decisions or completed validation. The exact Go issue
titles retain historical Tower/MiniJinja names solely for issue traceability.
Ordinary Go constructors/registration and the existing optional generator define
the current syntax subset; no Rust macro contract is claimed. Exact SSVE syntax
belongs to Go #81. Claims about TLS proxy/container validation require future Go
execution evidence. Go discovery implementation was checked against installed
Go 1.26.8 `src/cmd/go/internal/load/test.go` (`isTest` and generic rejection), after
consulting current upstream documentation through Context7.


## Executable inventory contracts

Every feature row has an executable inventory target derived from its stable ID:
`go test ./internal/parity -run '^TestFeatureInventory/<stableID>$'`.
These subtests check pinned checked-in source/test anchors, owner, implementing
issue, status and current behavior test declaration when implemented or partial.
They are inventory evidence, not behavioral implementation of planned families.
The JSON `target` remains the separate behavior-test destination; planned targets
may refer to future files and are not skipped or placeholder behavior tests.
The enclosing verifier audits all 19 shipped source and 18 test projects and the
complete tagged tree. Existing mutation regressions remain mandatory.

`TestCoreHTTPGolden` reads `testdata/core-http.json` through the public helper;
`nancytest/client_test.go` covers builder isolation, malformed configuration,
raw panic propagation, concurrency, overrides and public response assertions.

Issue75 configuration now has exact typed immutable bindings, startup defaults and
validation, with executable evidence in configuration_test.go and
configuration_external_test.go. See ../configuration.md for source adaptations.
JSON/XML/view/tracing/diagnostics configuration storage does not promote those
separate runtime adapter families.

## Issue 73: optional dependency lifetimes and module factories

Nancy v2.0.0 `Bootstrapper/Lifetime.cs`, `TypeRegistration.cs`,
`NancyBootstrapperBase.Initialize` and the default bootstrapper's request container
supply singleton, per-request, transient and container customization roles. Go uses
optional exact typed registrations, declared dependency edges and explicit cleanup
on the existing application/request owners; it does not force an external container.
Eager singleton prewarm precedes user startup. Explicit managed state factories
replace implicit IDisposable module ownership, while legacy state stays borrowed.
Adapter hidden graphs and callbacks remain trusted host responsibilities.

Evidence: TestDependencyLifetimesPublic, TestDependencyGraphValidation,
TestDependencyFactoryFailures, TestDependencyRequestsConcurrent,
TestDependencyCleanupOwnership, TestDependencyWaitCancellationAndFailureCache,
TestDependencyTransientAndPrewarmOrder, TestDependencyOverridesAndHostResolver,
TestDependencyHostFailuresAndInclude, TestDependencyReceivingHostAndNoFallback,
TestDependencyExactKeysConfigurationAndBorrowing,
TestDependencyRequestCleanupAndNativeAbort, TestManagedModuleState,
TestManagedStateErrorsOverridesAndConcurrent and the external
nancytest.TestDependencyBuilderConcurrent. Lifecycle scope is described in
[the lifecycle contract](../lifecycle.md). Global pipeline and admission policy
work remains outside this issue's implemented dependency scope.

| Named application/module pipelines, native middleware, bounded error/status recovery | Nancy v2.0.0 NamedPipelineBase, NancyEngine, Routing.DefaultRequestDispatcher, ErrorHandling.DefaultStatusCodeHandler | pipeline*_test.go; testdata/pipeline-release/main.go | [Contract and Go adaptations](../pipelines.md) |

Milestone04 JSON/XML body adapters now have executable coverage in
`TestBindingStructuredPublicNative`, `TestBindingJSONSafety`,
`TestBindingXMLSafety`, `TestBindingXMLExternalEntities`,
`TestBindingBodyHooks`, and `TestBindingXMLInheritedCustomNamespace`.
They adapt Nancy v2.0.0 `JsonBodyDeserializer`/`XmlBodyDeserializer` to bounded,
one-pass Go request ownership and Go json/xml tags. These tests cover ordinary
names, nested fields, collections, namespace/attribute/path mapping, custom
receivers, strict malformed/unsafe input and common binding policies. See
[binding.md](../binding.md) for explicit unsupported advanced mappings. This
records body-adapter evidence for #67/#66 without promoting response serializers,
response negotiation or complete Nancy serialization parity. Binding update, multipart,
custom registration and validation evidence is recorded below and in milestone-04.md.

Multipart (#65) now has source-to-test evidence against pinned Nancy HttpMultipart,
HttpMultipartBoundary and HttpFile: TestUploadMultipartLifetime (binary/repeated/empty
parts, preamble/epilogue and metadata), TestUploadMetadataAndHeaders (Unicode filename*,
original path spellings and invalid headers), TestUploadLimitsAndFailureCleanup and
TestUploadEpilogueCap (actual byte/part bounds), TestUploadNonseekableAndCache
(streaming body and shared binding cache), TestUploadMidStreamCleanup and
TestUploadsNativeRequestLifetime (cancellation/Abort and native chunked lifetime).
TestUploadsReceivingConfiguration verifies receiving Include policy and isolated temp
storage; FuzzMultipartBinding checks bounded malformed input and resource cleanup.
See [uploads.md](../uploads.md) for the streaming and ownership adaptations. #64
update policy, custom registration and native pre-parsed form evidence is recorded
below; milestone-04.md audits all eight issue contracts.


### Explicit binding extensions (milestone04 Task4)

| Nancy pinned role | Go adaptation | Executable evidence |
| --- | --- | --- |
| DefaultModelBinderLocator first matching user binder before fallback | Exact typed keys, duplicate rejection, explicit replacement and default fallback only when unregistered | TestExtensionRegistrationAndInclude; TestExtensionModelRawSelectionAndGuards; TestBindingModelPublicUnknownDerivation |
| IBodyDeserializer user before default | Exact media/type plus copied bounded bytes and JSON/XML safety preflight | TestExtensionCustomMediaOwnership; TestExtensionCustomBodyBoundsAndPreflight; examples/binding |
| ITypeConverter user before builtin | Exact value type, pointer traversal, once per attempted source and guarded decoded application | TestExtensionBodyAndConverterCounts; TestExtensionPointersAndExcluded; TestExtensionGuardedStructuredConvertersAcrossSources |
| IFieldNameConverter nonbody names | Optional named segment convention, deterministic alias/canonical collisions | TestBindingExtensionPublicComposition; TestExtensionUnknownCanonicalCollision |
| BindingConfig/DefaultBinder update policy | One common transactional policy across all adapters; canonical exclusions and NoOverwrite | binding_test.go; binding_body_test.go; upload_test.go; TestExtensionGuardedStructuredConvertersAcrossSources |
| Request body/form ownership | Copied native PostForm, borrowed multipart storage, independent request-owned readers | TestBindingExtensionsNativeMiddleware; TestExtensionPreparsedMultipartBorrowedLifetime |

Nancy reference: src/Nancy/ModelBinding and test/Nancy.Tests/Unit/ModelBinding at
pinned dbdbe9428caea06c17d34a507c9216fe35abadc4. Go intentionally withholds the old
model/host body stream, uses exact typed registration instead of scanning predicates,
and preserves original cause trees behind outward StageBinding errors. This does
not add response serialization or raw XML node/attribute mapping modes.


### Validation roles (milestone04)

| Nancy v2.0.0 authority | Go adaptation | Executable evidence |
| --- | --- | --- |
| Validation/DefaultValidatorLocator, CompositeValidator | Exact named type keys; ordered multiple validators; explicit missing fault | TestValidationRegistrySnapshotsAndInclude; TestValidationExplicitExternalRegistration |
| ModelValidationResult/Error, ModuleExtensions | Fresh ordered same-field/model results; direct and combined helpers | TestValidationDomainCompositionAndOwnership; TestValidationProtectedStatusAndDirectAuthority |
| DataAnnotationsValidator and its shipped fixtures | Declarative maintained tags; custom/model rules; display/localization policy | TestTagsRulesNestedMapPrivacyAndConcurrency; TestTagsNilTypeSetupMalformedAndCustom; TestValidationLocalizationAndConcurrency |
| FluentValidationValidator, factory/adapters and shipped fixtures | Independent typed Check/Use, required/length/range/nested, explicit external registration | TestValidationDomainCompositionAndOwnership; TestValidationNestedAndFluentImmutability; TestValidationExplicitExternalRegistration |
| Protected bind/validate role | Opt-in safe JSON 400/413/415/422, no rejected business side effects, cleanup | TestValidationProtectedInvalidHasNoSideEffects; TestValidationProtectedInfrastructureNeverBusiness; TestValidationUploadCleanupOnRejection; TestValidationNativeProtectedRoute |

Source pinned dbdbe9428caea06c17d34a507c9216fe35abadc4. Go adaptations and
library boundaries are explicit in [validation.md](../validation.md). Source
Composite.ToDictionary duplicate-field failure and module-level result accumulation
are deliberately replaced by ordered grouping and fresh per-call slices. No CLR
attribute inheritance, assembly scan or exact FluentValidation syntax claim is made.
