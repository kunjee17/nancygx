---
governs:
  paths: ['binding*.go', 'upload*.go', 'validation*.go', 'validationtags/**', 'examples/binding/**', 'examples/validation/**', 'scripts/quality/**']
  shapes: [acceptance-evidence, parity, ownership]
  verify: source
---

# Milestone04 — model binding and validation

This audits the eight implementing issues #61–#68. Nancy authority is v2.0.0,
commit **dbdbe9428caea06c17d34a507c9216fe35abadc4**; Go adaptations below are explicit.
Implementation/test evidence does not itself assert PR merge, issue closure or CI.
The milestone ends with these eight contracts; no milestone05 runtime work is included.

## Criterion audit

| Issue and criterion | Pinned Nancy source/test authority | Go implementation and executable evidence |
| --- | --- | --- |
| #68 source precedence | ModelBinding/DefaultBinder.cs; unit ModelBinding/DefaultBinderFixture.cs | binding.go/common policy; TestBindingSourcePrecedence, TestBindingTypedAliasSourcePrecedence, TestBindingPublicRequestIntegration |
| #68 repeated/nested/list/index/primitive values | ModelBinding/DefaultConverters and DefaultBinderFixture | binding_values.go/policy; TestBindingNestedCollections, TestBindingTypedContainers, TestBindingPresenceAndConversions, TestBindingParameterCapsAndArrays |
| #68 missing/empty and field-specific errors; UTF8/overflow | DefaultBinder.cs, converters and ModelBinding fixtures | TestBindingPresenceAndConversions, TestBindingExactTypedDecimalAndRawSpelling, TestBindingErrorGolden, TestBindingMalformedPathBoundaries, FuzzBindingFields |
| #67 JSON media and structured suffixes/charset | ModelBinding/DefaultBodyDeserializers/JsonBodyDeserializer.cs and shipped JsonBodyDeserializerFixture | binding_json.go/body; TestBindingBodyEmptyAndMedia, TestBindingStructuredBodies, TestBindingStructuredPublicNative |
| #67 nested/collections/primitives/custom values | JsonBodyDeserializer plus Json tests | TestBindingStructuredBodies, TestBindingStructuredPresence, TestBindingBodyHooks, TestBindingDecodedGuards, TestExtensionBodyAndConverterCounts |
| #67 malformed/empty/null/depth/bytes/one body/error mapping | JsonBodyDeserializerFixture and binding errors | TestBindingJSONSafety, TestBindingBodyLimits, TestBindingStructuredExactByteLimits, TestBindingStructuredCache, TestBindingStructuredPublicNative, FuzzBindingJSON |
| #66 XML/+xml typed mapping | ModelBinding/DefaultBodyDeserializers/XmlBodyDeserializer.cs; Xml and body-deserializer fixtures | binding_xml.go/body_schema; TestBindingStructuredBodies, TestBindingBodyEmptyAndMedia, TestBindingStructuredPresence |
| #66 names/attributes/namespace/collections/custom conversion | XmlConfiguration.cs; DefaultBodyDeserializers/XmlBodyDeserializerfixture.cs | TestBindingXMLCollectionCustomFirst, TestBindingXMLInheritedCustomNamespace, TestBindingBodyHooks, TestExtensionXMLCollectionRawConverterSelection, TestExtensionXMLCollectionConverterOverlayMemo |
| #66 unsafe entities/malformed/truncation/depth/bytes | XmlBodyDeserializer and Xml fixtures | TestBindingXMLSafety, TestBindingXMLExternalEntities, TestBindingCategoryDepthCaps, TestBindingStructuredExactByteLimits, FuzzBindingXML |
| #65 multipart metadata/readable files/repeated text/binary | HttpFile.cs, HttpMultipart.cs, HttpMultipartBoundary.cs; HttpMultipartFixture.cs | upload*.go; TestUploadMultipartLifetime, TestUploadMetadataAndHeaders, TestUploadSupportedExtendedMetadata |
| #65 nonseekable/chunked/buffering/spooling/ownership | HttpMultipart and HttpFileStream; HttpMultipartFixture | TestUploadNonseekableAndCache, TestUploadAggregateMemory, TestUploadsNativeRequestLifetime, TestUploadDiskAndCancel, TestUploadOpenCleanupRace |
| #65 aggregate/count/file caps, unsafe names, malformed boundaries/truncation, cancellation cleanup | HttpMultipartFixture; HttpFile metadata | TestUploadLimitsAndFailureCleanup, TestUploadMalformed, TestUploadEpilogueCap, TestUploadMidStreamCleanup, TestUploadsReceivingConfiguration, FuzzMultipartBinding |
| #64 existing models/overwrite/no-overwrite/partial updates | ModelBinding/BindingConfig.cs, DefaultBinder.cs; DefaultBinderFixture.cs | BindInto/common policy; TestBindIntoPolicies, TestBindingGuardsAndNoOverwrite, TestBindingConvertedStructPolicy, TestBindingConvertedMapPolicy |
| #64 BodyOnly/IgnoreErrors/exclusions, missing body | BindingConfig and DefaultBinderFixture | TestBindingBodyOnly, TestBindingZeroLengthPhysicalBody, TestBindingWholePresenceAndProtectedShapes, TestBindingSourceBoundariesAndMapAtomicity |
| #64 nested/collection server-owned exclusions all sources | DefaultBinder and BindingConfig fixtures | TestBindingNestedCollections, TestBindingStructuredPresence, TestUploadBindingPolicies, TestExtensionGuardedStructuredConvertersAcrossSources, TestExtensionXMLCollectionConverterGuardedOldAliases |
| #63 model/body/value registration and selection | IModelBinder, IBodyDeserializer, ITypeConverter; DefaultModelBinderLocator, DefaultBinder | binding_extensions*.go; TestExtensionRegistrationAndInclude, TestExtensionModelRawSelectionAndGuards, TestExtensionCustomMediaOwnership, TestBindingModelPublicUnknownDerivation |
| #63 aliases/naming/user precedence/competing declarations | IFieldNameConverter, DefaultFieldNameConverter, DefaultModelBinderLocator; ModelBinding fixtures | TestBindingExtensionPublicComposition, TestExtensionUnknownCanonicalCollision, TestBindingNamingRejectsOriginalBoundsBeforeCallback, TestBindingNamingRequiresOneIdentifierSegment |
| #63 state preservation/no-handler diagnostic/converter errors/unrelated builtin | DefaultBinder and locator fixtures | TestExtensionErrorsAreFatal, TestExtensionPointeeFallbackAndMissingMedia, TestExtensionHeaderOnlyAndConcurrentSnapshots, TestExtensionSnapshotTypedOwnership, TestBindingExtensionsNativeMiddleware |
| #62 registration/composition/results/direct and combined convenience | Validation/DefaultValidatorLocator.cs, CompositeValidator.cs, ModuleExtensions.cs; corresponding core fixtures | validation*.go; TestValidationRegistrySnapshotsAndInclude, TestValidationDomainCompositionAndOwnership, TestValidationProtectedStatusAndDirectAuthority |
| #62 multiple same-field/model/nested failures/messages/localization | ModelValidationResult/Error and core ValidationResultFixture; DataAnnotations display fixtures | TestValidationDomainCompositionAndOwnership, TestValidationNestedAndFluentImmutability, TestValidationLocalizationAndConcurrency |
| #62 structured client failures without business effects | ModuleExtensions bind/validate role; core validation fixtures | BindValidated; TestValidationProtectedInvalidHasNoSideEffects, TestValidationProtectedInfrastructureNeverBusiness, TestValidationNativeProtectedRoute, TestValidationUploadCleanupOnRejection |
| #61 declarative and independent fluent/custom integration roles | DataAnnotationsValidator.cs and FluentValidationValidator.cs; both shipped Nancy.Validation.*.Tests suites | validationtags and root Rules/Check/Use; TestTagsRulesNestedMapPrivacyAndConcurrency, TestTagsNilTypeSetupMalformedAndCustom, TestValidationDomainCompositionAndOwnership |
| #61 independent contract/explicit external registration/migration/missing diagnostics | IModelValidator, factories and locator; shipped factory/custom/fallback fixtures | Validator[T], ValidatorFunc[T]; TestValidationExplicitExternalRegistration, TestValidationRegistrySnapshotsAndInclude; docs/validation.md |
| #61 required/length/range/composed/nested/custom/multiple cases | DataAnnotationsValidatorFixture, DefaultValidatableObjectAdapterFixture, PropertyValidatorFixture; FluentValidation factory/adapter fixtures | TestValidationDomainCompositionAndOwnership, TestValidationNestedAndFluentImmutability, TestTagsRulesNestedMapPrivacyAndConcurrency, TestTagsNilTypeSetupMalformedAndCustom |

The Fluent package's EmailAdapterFixture is commented out; no nonexistent shipped
email behavior test is claimed. Actual implementation and factory/adapter fixtures
establish its integration roles; Go representative rule tests supply executable behavior.
Source/test directories can be inspected in the
[pinned Nancy tree](https://github.com/NancyFx/Nancy/tree/v2.0.0).

## Deliberate Go adaptations and boundaries

Field-source precedence is form/multipart over query over route; JSON/XML combine
with higher-priority selected nonbody values through the same presence/policy layer.
BodyOnly means physical body inputs, including forms; no body makes no update.
IgnoreErrors preserves good leaves while malformed syntax/limits/config/cancellation
stay fatal. NoOverwrite uses Go zero leaves; arrays/indexed updates preserve tails.
Strict updates commit only after all policy checks. Exclude/immutable bind tags cover
nested/collection targets without exposing the old protected model to custom binders.

Aliases and naming conventions precede canonical field application. Naming callbacks
receive one identifier after original depth/index bounds; transformed paths are rejected.
JSON/XML use Go json/xml tags and typed custom decoder boundaries. XML +xml matching
is broader than Nancy's vendor-only branch, intentionally documented. Unsupported raw
XML node/attribute modes, CLR attributes and arbitrary serializer compatibility are
not promised. DTD/directives cannot perform entity I/O. Bytes/fields/depth/elements
are configured limits, not assumptions about Content-Length or chunking.

Multipart uses private generated spool names, typed immutable metadata and request-owned
readers. Client filenames are metadata only. Framework-created resources are finalized
on every path; native pre-parsed multipart storage remains host-owned. Retention requires
an explicit copy before scope closes. Cancellation is cooperative; no detached callbacks.

Validation is independent of HTTP/tag libraries and supports primitives, pointers and
custom models explicitly. Exact type identity avoids implicit scanning/coercion. Missing
validators fail safely rather than silently authorizing a protected route. Results are
fresh, duplicate failures grouped, model paths empty and localization metadata value-free.
Go required/rune semantics differ from CLR values/UTF16. Optional tags offer maintained
declarative rules, while fluent custom composition remains independent. Direct cycles/
budgets fail before library callbacks; private upload graphs are opaque; map keys are
redacted. Setup completes before concurrent validation. See validation.md for exact API.

Only BindValidated maps expected client failures to JSON400/413/415/422; all direct
errors retain application policy. Callback panic/config/cancel trees cannot be handled
as input merely because a nested BindingError exists. Business callback arity/reflection
and existing Bind/BindInto are unchanged. No response serialization/negotiation slice
from milestone05 was added.

## Reviewed XML retained-storage limitation

bindingXMLTree currently copies token/raw descendant storage into ancestors to support
existing custom decoder namespace behavior. Retained work/storage can grow with body
bytes times configured nesting depth, plus token overhead; default body1MiB/depth64 and
field/element caps bound it, but this is not a linear-memory implementation. Raising caps
raises amplification. The final audit explicitly retains and documents this Minor;
it is not reported fixed. A coherent token-range/single-buffer rewrite would require
custom decoder lifetime/namespace regressions and is not silently included here.

## Verification and delivery

The shared `sh scripts/quality/check.sh` serially runs formatter negative fixtures/check,
generator freshness, parity verifier, build/vet/test/race for root plus research/http,
research/support and research.tmp, capture and all binding parser/extension fuzz smokes,
then coverage-backed pinned go-crap v0.5.1 threshold30 with pessimistic missing coverage.
Each module uses its own measured profile/import mapping. Only root research exclusion
`(^|/)research/` is retained because those independent modules are separately scanned.
Optional validationtags is included in the root profile/scanner. Formatter negative
fixture output is intentional and its successful harness exit is preserved.

Implementation receipts and exact source hashes are retained in the milestone task5
report; merge/CI/issue closure remain controller delivery steps. The original Task4
2-second extension fuzz coordinator deadline failure remains recorded with its
5-second diagnostic pass; no target failure is whitelisted or internal race asserted.
