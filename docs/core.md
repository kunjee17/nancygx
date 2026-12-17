---
governs:
  paths: ['context.go', 'values.go', 'handler.go', 'nancy.go', 'response.go', 'url.go', 'link.go', 'module.go', 'catalog.go']
  shapes: [public-api, request-state]
  verify: source
---

# Request context and values

Handlers receive the original `*http.Request`, resolved `Route`, decoded `Params`,
and a new `Items Dictionary` for each dispatch. Legacy `c.Param(name)` still
returns `(string, bool)`. Use `nancygx.Param[int](c, "id")` or
`nancygx.Query[[]int](c, "id")` for explicit conversion.

`Dictionary` is `map[string]any`; `Lookup` returns a `Value`. Zero `Value` is
missing; `ValueOf(nil)` is present null; `ValueOf("")` is a present empty string.
`Exists`, `IsNull`, and `Raw` expose those distinctions. Arbitrary application
objects retain caller ownership; concurrent map mutation needs coordination.

`Convert[T]` supports primitive string/bool/integer/float types, named aliases,
and flat slices of those types. Source slices must have a statically primitive
element type, including named primitive types; interface-element slices such as
`[]any`, nested slices, maps, pointers and structs are unsupported even when empty.
Conversion uses decimal integers and checked ranges.
Fractional integer conversions, unsupported models and nonfinite floats fail.
A one-element slice may convert to a scalar; repeated scalars return
`ErrMultipleValues`; empty slices only convert to slices. Slice order is preserved.
Errors distinguish `ErrMissingValue`, `ErrNullValue`, `ErrConversion` and
`ErrMultipleValues` via `errors.Is`; they never include submitted values.

`c.RawURI()` and `c.RawQuery()` retain dispatch-entry spelling, falling back to
`Request.URL.RequestURI()` when RequestURI is absent. `c.Query()` returns a new
request-owned dictionary of `[]string`, using `url.ParseQuery` exactly once.
Plus becomes space; `%252F` becomes `%2F`. Malformed escaping, semicolon separators,
and decoded invalid UTF-8 return an error and a nil map. Query never reads bodies.
These explicit errors, key-without-equals as an empty string, and checked Go
conversion are intentional adaptations from Nancy dynamic coercion.

`c.Response` is nil before a result exists. After hooks and status processing can
inspect the current materialized response. After normal dispatch it holds
the validated materialized result (default status 200). Handler errors, recovered
panics and invalid metadata produce safe status 500. Its headers and body are
copied for this request, protecting reusable responses from retained-context
mutation. This is the materialized result before HTTP framing and HEAD/body
suppression. `http.ErrAbortHandler` still propagates. Application mutation during
an active dispatch needs synchronization.

Tests: `TestValuesDistinguishPresenceAndMultiplicity`,
`TestValueConversionsRejectInvalidAndOverflow`, `TestPrimitiveConversionBoundaries`,
`TestQueryErrorsAndRawURLPreservation`, `TestQueryFallbackAndOwnership`, and
`TestRequestContextConcurrentIsolation`. Body binding, general model conversion,
lifecycle pipelines are documented in pipelines.md.

## Responses and references

`Response.Validate() error` checks status and headers without mutation.
`ToResponse(any) (Response, error)` accepts nil (empty 200), string (UTF-8 text),
[]byte (binary), Response and nonnil *Response. It normalizes zero status to 200
and copies body and all header slices. Unsupported values, including nil response
pointers, return `ErrUnsupportedResponse`; invalid metadata returns
`ErrInvalidResponse`. Errors omit submitted values. This explicit helper does not
expand accepted handler signatures. Use `Status(code)` for status results.
Repeated headers remain ordered. Final statuses are 200–599; informational results
are rejected. Transport still owns Content-Length, strips Transfer-Encoding,
suppresses HEAD bodies and enforces empty bodies for 204/205/304.

`ExpandPath(basePath, input string) (string, error)` expands only `~/` references
against the host application's explicit base path, independently of module prefixes.
Empty base or `/` means root. Absolute paths, ordinary relative references
(including `../`) and external URIs retain their reference semantics. Paths and
fragments escape spaces/Unicode once and preserve existing percent escapes,
including `%2F` and `%252F`. Opaque URI components (such as mailto and urn references) must already be escaped;
raw spaces, non-ASCII and characters outside URI opaque grammar are rejected.
Valid percent escapes are preserved unchanged. This applies to Link targets and
absolute extension relations as well. Query text must already be escaped; construct it with
`url.Values.Encode()`. Malformed percent escapes, controls and backslashes fail
with `ErrInvalidURL`. Bases must be absolute paths without query, fragment,
authority or decoded dot segments. Application-relative paths also reject decoded
dot segments and a second leading slash. These explicit validation rules are Go
safety adaptations to Nancy ToFullPath; routing is unchanged.

`LinkHeader(links ...Link) (string, error)` emits links in order, preserving
duplicates. `Link` has URI, Rel, Type, Title strings and Params Dictionary.
The relation is required and emitted first; remaining names sort by ordinal
spelling. Params values are strings or nil flags; empty strings emit quoted empty
values. Names are tokens, unique ignoring case, and cannot collide with rel/type/title.
Quotes and backslashes are escaped. Controls, invalid URI/media type or unsupported
parameter values return `ErrInvalidLink`. Input maps remain unchanged.
The IANA `http://www.iana.org/assignments/relation/` prefix contracts to its name;
relation spelling is retained. Registered relation names use HTTP token grammar;
absolute extension relation URIs are accepted. Rejecting empty parameter names and
escaping quoted values deliberately tighten Nancy's .NET string serialization.
Empty input yields an empty header. No implicit stringifier hides errors.

```go
path, err := nancy.ExpandPath("/app", "~/café")
if err != nil { panic(err) }
header, err := nancy.LinkHeader(nancy.Link{URI: path, Rel: "up"})
if err != nil { panic(err) }
response, err := nancy.ToResponse(nancy.Text("hello").WithHeader("Link", header))
if err != nil { panic(err) }
// path: /app/caf%C3%A9; response.StatusCode: 200
```

Tests: `TestResponseValidationAndConversion`, `TestExpandPathGolden`,
`TestExpandPathRejectsUnsafeInput`, and `TestLinkHeaderGoldenAndValidation`.

## Module composition and service boundary

`Clone`, `WithID`, `WithState`, registration and `Include` return independent
snapshots. `ID`, `Prefix`, `Routes` and `Modules` inspect registration; route and
module collections are copies. Route.Module retains the prefix and Route.ModuleID
identifies the owner. Explicit IDs are opaque, case-sensitive valid UTF-8 without
spaces or controls, unique even for empty declarations. Anonymous modules remain
composable, including shared prefixes. Local updates do not rewrite included owners.

`StateFactory func(*Context) (any,error)` runs once for the selected module, after
route parameters exist and before Before hooks; 404/405 and other owners skip it.
The result is `Context.ModuleState`. Errors and ordinary panics produce safe 500;
http.ErrAbortHandler propagates. Factories must allocate fresh mutable request
values. `WithStateOverride(request, moduleID, value)` clones request metadata and
its override map; explicit nil is present and skips the factory. Stable explicit
IDs are required for overrides. Application dependencies captured in closures and
values supplied in overrides remain caller-owned and require synchronization when
shared. Request context cancellation propagates normally; handlers own reacting to it.

`NewCatalog` is optional: ordinary Include and generated Module() remain concise.
Module(id, ModuleFactory) registers ordinary `func() (*Nancy,error)` factories;
Extension(id, Extension) registers `func(*Nancy) (*Nancy,error)` transformations.
Each fluent call returns a snapshot. ReplaceModule/ReplaceExtension retain the
original slot and require an existing registration. Module and extension ID spaces
are independent. Build(base) clones the base, executes surviving module factories
once in declaration order, assigns IDs, includes them, then runs extensions in
order. Replaced factories never execute. Nil bases/results and conflicting IDs
fail. Errors name the registration and preserve causes for errors.Is. Declaration
validation panics with ErrInvalidModule, ErrDuplicateModule or
ErrInvalidRegistration. Build converts declaration/factory panics to errors.

Without application startup hooks, successful synchronous registration is readiness: Nancy is immediately a
standard http.Handler, without a poll method or second dispatcher. Registration
snapshots can be concurrently reused; captured shared dependencies must be
caller-synchronized. Standard middleware owns admission, short circuits and its
own failures. Explicit application/request cleanup and startup/shutdown are described in lifecycle.md.
Managed scopes are documented in lifecycle.md; Nancy does not implicitly dispose legacy state or captured resources. See examples/middleware and
internal/corefixture for native middleware and external exported factories.

Named application/module pipelines and native module middleware use the single request
execution context and finalizer. See [pipelines.md](pipelines.md) for ordering, bounded
error/status handling, writer capabilities and constructor ownership.

Optional bounded admission and cooperative request budgets belong to Application;
see [lifecycle.md](lifecycle.md). Zero policy preserves ordinary bare Nancy dispatch.

Typed request model updates are described in [binding.md](binding.md).
