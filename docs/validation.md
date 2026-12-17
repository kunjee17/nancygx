---
governs:
  paths: ['validation*.go', 'validationtags/**', 'examples/validation/**', 'internal/corefixture/validation.go']
  shapes: [public-api, ownership, errors, adapters]
  verify: source
---

# Validation

A domain validator implements `Validator[T].Validate(context.Context, T)
returning `(ValidationResult, error)`. `ValidatorFunc[T]` adapts a function.
`ValidateWith(ctx, model, validator)` invokes it with cancellation/panic guards and
returns an owned error slice. The domain contract imports no HTTP/binding/library
objects. Models and captured callback state stay borrowed; callbacks should be pure
and safe for concurrent calls. No deep clone or forced callback preemption is promised.

`ValidationResult.Errors` is an ordered slice of `ValidationIssue{Field, Code,
Message}`. Empty means valid. Invalid data has issues and nil error; a fault returns
zero result and a nonnil error, discarding partial failures. Empty Field means
model-level failure. Canonical Go paths such as `Children[0].Name` are case-sensitive.
Multiple errors for the same field survive in order. `Grouped()` returns a fresh
map of fresh slices; map iteration order is unspecified. Results never accumulate
in application/module state. Custom field/code/message strings are trusted policy.
Default messages contain no submitted values, filesystem paths or decoder errors.

## Register and call

```go
rules := nancy.Rules[Customer]().
    Use(nancy.Required("Name", func(m Customer) string { return m.Name })).
    Use(nancy.Length("Name", func(m Customer) string { return m.Name }, 1, 5)).
    Use(nancy.Range("Score", func(m Customer) int { return m.Score }, 0, 10))
app, err := nancy.New("/").ConfigureValidation(
    nancy.WithValidator("customer", rules),
)
if err != nil { panic(err) }
app = app.Post("/customers", nancy.BindValidated(
    func(c *nancy.Context, m Customer) (nancy.Response, error) {
        return nancy.Text("created").WithStatus(201), nil
    },
))
```

Import alias `nancy` is `github.com/kunjee17/nancygx`. A complete runnable example
is `go run ./examples/validation` (port 8080). Existing `examples/binding` demonstrates
binding extensions independently. A validator from another package is imported and
passed explicitly to `WithValidator`, as in `internal/corefixture/validation.go` and
`TestValidationExplicitExternalRegistration`; no assembly scan/container is required.

`ConfigureValidation(...ValidationOption)` returns a validated immutable clone.
Names must be nonblank and trimmed. Validator names are unique across exact type
keys; different names for the same T compose in registration order, including after
earlier data-invalid results. Keys use `reflect.TypeFor[T]`: T and *T differ; aliases
share identity, defined types do not. Primitive and interface models work in core.
Nil/typed-nil validators are rejected. `ReplaceValidator(name, validator)` requires
an existing same name and type and preserves its position. Missing replacement and
duplicate registration are configuration errors. `ComposeValidators` also composes
explicit domain validators; an empty composition is an intentional no-op.

`Include` imports validators app-wide, receiver then included order. Duplicate names
or localizer declarations panic through existing Include declaration handling;
replacement intent is consumed before import. Receiving configuration still governs
binding/upload limits. Replace after Include explicitly to change imported policy.
Missing exact-T validators always fail with `ErrMissingValidator` and
`ErrInvalidConfiguration`, even when another type is registered. Register an explicit
no-op to authorize accepting all models. This is deliberately stricter than Nancy's
factories-present/type-missing no-op.

`Validate(c, model)` resolves registered validators. `BindAndValidate[T](c,
options...)` runs existing Bind then Validate and returns `(T, ValidationResult,
error)`. Invalid data returns the bound model plus invalid result; callers must check
`IsValid()` before business actions. Binding/validation faults return zero T and zero
result. Direct helpers leave response/status policy to the caller. Existing Bind and
BindInto behavior is unchanged; no atomic BindInto-plus-validation helper is implied.

## Independent typed rules and localization

`Rules[T]()` returns an immutable fluent value. `Check(field, code, message,
func(context.Context, T)(bool,error))` emits one issue on false; an error aborts.
`Use(Validator[T])` composes custom multi-error rules. Accessors, predicates and nested
validators run inside guards. Nil accessors/predicates and invalid bounds are safe
configuration faults at invocation, never warmed by running application validators
at startup. Methods introduce no new generic parameters.

- `Required[T,V comparable](field, func(T)V)` rejects the Go zero V; pointer types
  express presence. Whitespace-only strings remain present; use a nonblank Check.
- `Length[T](field, func(T)string, min, max)` uses inclusive Unicode rune counts.
- `Range[T,V ValidationNumber](field, func(T)V, min, max)` is inclusive, rejects
  NaN/nonfinite values and nonfinite/reversed bounds. It preserves integer comparison.
- `Nested[T,V](field, func(T)V, Validator[V])` prefixes child paths; child empty path
  becomes the parent field, indexed paths append directly. Optional/nil handling is
  the child validator's explicit policy; there is no implicit dereference or skip.

Regex, equality/comparison, email, nonblank and cross-field/model policy use Check or
custom validators. UploadedFile rules use its typed metadata, never its client filename
as a server path. `Rules.Localize(ValidationLocalizer)` supplies standalone localization.
Application-wide localization uses `WithValidationLocalizer(name, function)`; only one
is allowed, with same-name `ReplaceValidationLocalizer` for replacement.

The localizer receives context and `ValidationMessage{Field, Code, Message}`, with no
submitted value/raw rule parameters. Empty output retains the prior message. Use
context values chosen by application middleware for language; no implicit language
parser or locale singleton exists. Hook errors/panics/cancellation discard partial
localization. Avoid configuring both standalone and app localization unless two passes
are intended. Custom messages/display names are trusted application output policy.

## Protected routes and fault handling

`BindValidated(func(*Context,T)(Response,error), ...BindingOptions)` returns the
already supported `func(*Context)(Response,error)` handler. It captures copied options
and invokes business exactly once after valid binding, valid model and a live scope/
context. It never invokes business on malformed input, limits, validation failure,
missing validator, callback fault, cancellation or Abort.

Only this opt-in helper maps expected client failures to JSON
`ValidationFailure{Kind, Errors []ValidationIssue}` with Content-Type application/json:

| Failure | HTTP | Kind |
| --- | --- | --- |
| Malformed binding input | 400 | binding |
| Unsupported media | 415 | binding |
| Input/resource limit | 413 | binding |
| Invalid model | 422 | validation |

These handled replies pass normal response lifecycle; they do not invoke OnError.
Direct helpers and unhandled server faults retain existing OnError/status authority.
No global error mapping, response formatter or negotiation was added. Whole error trees
are checked so a nested client error cannot conceal configuration/panic/cancellation.
Upload cleanup still runs after rejection/fault/Abort/cancel; retain content only with
explicit `io.Copy` before request scope closes. Returning upload handles does not retain it.

Validation faults use outward `ExecutionError{Stage: StageValidation, Cause:
*ValidationError}` with kind missing/configuration/canceled/infrastructure. Binding
faults retain StageBinding. `ValidationError.Error()` is fixed safe text, while
`Unwrap` preserves original trees for errors.Is/As. ErrValidation identifies all faults;
ErrMissingValidator/ErrInvalidValidation provide diagnostics. Default client DTOs never
serialize fault causes. Exact returned/panicked `http.ErrAbortHandler` promotes native
Abort; wrapped Abort is ordinary error. Every callback panic is fatal configuration,
including a panicked canceled error, with the native safe panic marker. Returned
wrapped/joined canceled/deadline errors are fatal even with a live parent. Context/scope
checks run before/after callbacks, between composition members and before business.
Callbacks run synchronously and must cooperate with cancellation themselves.

## Optional maintained tags

`validationtags.New[T](...Config) (nancy.Validator[T], error)` accepts a struct or
one pointer-to-struct T. It owns a fresh `validator/v10` instance with
`WithRequiredStructEnabled`. `Config.Setup func(*validator.Validate) error` runs once
before publication; complete all Register methods there and do not retain/mutate the
pointer afterward. Registration is not concurrent-safe. Application callbacks/captured
state remain caller-owned. No zero-model validation runs at startup. The adapter never
enables private-field validation; Setup is trusted policy, not a sandbox.

The same root module pins `github.com/go-playground/validator/v10 v10.30.6` and its
explicit transitive dependencies. The pinned module requires Go1.26.0 and was verified
with installed Go1.26.8, `GOTOOLCHAIN=local`; no new toolchain was downloaded. This is a
verified compatible pin, not a globally-latest claim. Only validationtags imports the
library; the root package/generator import closure remains stdlib/root-only. The adapter
belongs to root ./... tests/race/coverage/CRAP, with no hidden separate module.

The maintained tags cover required/length/range/nested/dive/custom and struct rules,
avoiding a competing tag language. Tag rules may stop at the first failure per field;
composed independent validators preserve multiple failures across rule sources. Custom
struct rules can report multiple failures. The adapter copies safe code/message/path
metadata without Value(), raw Error() or arbitrary Param(). Unknown custom tag codes
fall back to invalid. Maps always redact keys to `[*]` while preserving exported nested
field paths and numeric slice indexes. Unrecognized namespaces fall back to model path.
Adapter errors sort stably by safe field/code/message to remove map iteration ordering.

Nil *struct is model-invalid with a model-level required issue. Unsupported T,
InvalidValidationError, malformed tags and setup faults are server/configuration faults.
Direct models receive bounded exported-field graph preflight: defaults MaxDepth64/
MaxNodes10000, configurable positive maxima256/1000000; zero selects defaults. Cycles or
excess graph budgets return model-level structure-invalid data before library callbacks.
Shared acyclic aliases are allowed and counted each visit. Private fields,
validate:"-" fields and opaque UploadedFile owners are skipped. No user formatting
methods run in preflight; map keys and values are checked without exposing key text.
Application rule callbacks remain responsible for any recursion they initiate.

## Nancy migration

Authority is Nancy v2.0.0 commit dbdbe9428caea06c17d34a507c9216fe35abadc4:
[core validation](https://github.com/NancyFx/Nancy/tree/v2.0.0/src/Nancy/Validation),
[DataAnnotations source/tests](https://github.com/NancyFx/Nancy/tree/v2.0.0/test/Nancy.Validation.DataAnnotations.Tests),
[FluentValidation source/tests](https://github.com/NancyFx/Nancy/tree/v2.0.0/test/Nancy.Validation.FluentValidation.Tests).
DataAnnotations fixtures supply required/length/range/regex/custom/model/display-name
roles; the Fluent suite supplies factory/custom/fallback roles (its Email fixture is
commented out). The actual Fluent implementation supplies failure/descriptor conversion.
Go explicit safe field/code/message metadata serves the localization/descriptor role;
no automatic schema enumeration or attribute inheritance is promised.

Go required zeros differ from CLR nonnullable value types; pointer presence and
nonblank rules are explicit. Length uses Unicode runes rather than UTF-16 code units.
Go keeps case-sensitive canonical fields. Ordered grouping preserves duplicate-field
failures instead of reproducing CompositeValidator.ToDictionary exceptions. Results are
fresh per call rather than accumulated module state. Declarative tags and independent
fluent/custom roles are implemented without CLR attribute syntax, assembly scans or
exact FluentValidation API compatibility. See [milestone-04.md](milestone-04.md) for
criterion-level executable evidence and remaining bounded XML storage limitation.
