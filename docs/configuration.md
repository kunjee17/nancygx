---
governs:
  paths: ['configuration*.go']
  shapes: [public-api, startup-validation, ownership]
  verify: source
---

# Typed component configuration

`app.Configure(options...) (*Nancy,error)` returns a validated immutable snapshot.
`WithConfig[T](value)` supplies one explicit override per exact type;
`ReplaceConfig[T](value)` requires an existing registration. Duplicate explicit
keys return ErrDuplicateConfiguration. Missing keys return ErrMissingConfiguration;
invalid options, values, providers and validators return ErrInvalidConfiguration.
Provider and validator causes remain available through errors.Is. Errors never
format submitted configuration objects.

`Config[T](source)` uses reflect.TypeFor[T], preserving explicit interface keys;
there is no primitive conversion or interface search. Nancy and Context implement
ConfigurationSource through ConfigurationValue(reflect.Type) Value. Nil keys are
missing. Builtin structs are copied values; private registry maps never escape.
Custom pointer/map/slice contents and captured provider dependencies remain
caller-owned and immutable by contract. No general deep copy is promised.

`WithConfigDefault[T](func()(T,error))` registers one user default provider;
`ReplaceConfigDefault` requires a previous provider or builtin default binding.
All options apply before providers run. Newly registered/changed providers execute
once, in option registration order, only without explicit overrides. Nil results
omit the value; failures/panics return no application. Resolved providers never
rerun on getters, unrelated Configure, Clone or requests. Zero options only clone.
Factories must be pure startup functions. Applications own external resource
acquisition and disposal; these providers are not lifecycle hooks.

```go
app, err := nancygx.New("/").Configure(
    nancygx.WithConfig(nancygx.RequestConfig{ParameterLimit: 200}),
    nancygx.WithConfig(nancygx.RoutingConfig{IgnoreCase: true}),
)
if err != nil { panic(err) }
config, err := nancygx.Config[nancygx.RequestConfig](app)
```

Each New has independent builtin value bindings. JSONConfig defaults to utf-8,
false casing/enum/null flags, MaxBodyBytes 1048576 and MaxDepth 64. XMLConfig uses
the same encoding/limits with EncodingEnabled false. ViewConfig and TracingConfig
flags default false, including production-safe DisplayErrorTraces irrespective of
compiler flags. DiagnosticsConfig defaults disabled, empty password, /_Nancy path,
__ncd cookie and 15 minute sliding timeout. RequestConfig.ParameterLimit is 1000.
RoutingConfig shares the existing Routing/WithRouting and HEAD/405 policy binding.
The receiving application supplies config to all included modules and routing
callbacks, predicates, hooks and selected handlers.

Zero encoding/body/depth/parameter/timeout values normalize to defaults; utf8 and
UTF-8 normalize to utf-8. Negative limits, depth over 10000, parameter limits over
1000000, other encodings, unsafe diagnostics paths and invalid cookie tokens fail
at startup. Custom ConfigurationValidator.ValidateConfiguration runs at startup.

Query counts nonempty encoded ampersand-delimited pairs, including repeated keys,
before ParseQuery materialization. Exceeding the configured limit returns
ErrParameterLimit and nil data; no truncation, partial dictionary or body read
occurs. Each successful call returns fresh maps/slices. URL-encoded form binding reuses
this limit. Multipart limits and request-owned spool cleanup are described in [uploads](uploads.md).

# Source adaptations and adapter scope

Pinned Nancy v2.0.0 dbdbe9428caea06c17d34a507c9216fe35abadc4 uses CLR type-name
strings in Configuration/NancyDefaultConfigurationProvider and a case-insensitive
DefaultNancyEnvironment. Go uses exact reflect.Type keys without global mutable
StaticConfiguration. DefaultNancyEnvironmentConfigurator evaluates shadowed
providers; Go skips them deliberately, so shadowed side effects do not execute.
Extensions/StringExtensions.AsQueryDictionary materializes then truncates unique
keys; Go rejects excess encoded pairs before allocation. The legacy Mono async
upload switch has no Go role; body/spool ownership replaces stream switching in04.

JSON/XML body adapters enforce their byte/depth configuration. View/tracing/diagnostics types store configuration only. JSON casing,
enum and response adapters arrive in05;
XML body binding is implemented; XML response formatting is05, view rendering remains later, error detail is lifecycle
Task4 and full tracing/diagnostics dashboard belong to10. The configuration-only view, tracing and diagnostics types do not
assert that view rendering, tracing or a diagnostics dashboard exist.

Evidence: configuration_test.go and configuration_external_test.go cover defaults,
normalization, providers, validation, exact keys, snapshots, caller ownership,
parent Include settings, query boundaries and concurrent status/value isolation.

Dependency constructor Scope implements ConfigurationSource, so Config[T](scope)
reads the same accepted application snapshot during singleton prewarm and request
construction. Dependency lifetimes and cleanup ownership are described in
[lifecycle](lifecycle.md); configuration values remain separate immutable bindings.

Named application/module pipelines and native module middleware use the single request
execution context and finalizer. See [pipelines.md](pipelines.md) for ordering, bounded
error/status handling, writer capabilities and constructor ownership.

AdmissionConfig uses the same typed configuration snapshot. Application owns bounded
event-driven admission and cooperative deadlines; see [lifecycle.md](lifecycle.md).

BindingConfig is a builtin by-value category. MaxFormBytes and MaxQueryBytes
normalize zero to 1048576 and reject negatives or values above 1073741824.
MaxDepth defaults to 64 and is bounded by 256. MaxFields and
MaxCollectionElements default to 1000 and are bounded by 1000000.
See [binding.md](binding.md) for source priority, update policy and format scope.

`UploadConfig` is an immutable built-in category. Defaults, validation, memory/disk
limits and TempDir ownership are defined in [uploads.md](uploads.md).


`ConfigureBinding` registers immutable named optional binders, media deserializers,
value converters and a field naming convention. Its With/Replace helpers are
independent of typed category Configure and do not require Build. Custom media
limits use BodyDeserializerConfig (zero defaults: 1MiB, depth64; maxima: 1GiB,
depth256), intersected with BindingConfig and JSON/XML category bounds. Included
registrations are imported with strict duplicate validation. See [binding.md](binding.md).

Validation declarations use `ConfigureValidation` with named `WithValidator`/
`ReplaceValidator` options and an optional named localizer. They are separate from
component default providers and use exact generic type identity. Include imports
validators app-wide in deterministic order; missing exact-type validation is a
configuration fault. The optional validationtags adapter owns a freshly configured
instance and completes all setup before concurrent use. See [validation.md](validation.md).
