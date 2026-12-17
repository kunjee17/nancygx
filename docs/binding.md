---
governs:
  paths: ['binding*.go']
  shapes: [public-api, request-state]
  verify: source
---

# Model binding

`Bind[Model](c)` creates a model. `BindInto(c, &model, options...)` updates an
existing model. Both return errors at `StageBinding`. `BindingError` exposes safe
field paths and codes; its cause remains available through `errors.Is` and
`errors.As`, and is excluded from JSON. At most one `BindingOptions` is accepted.

URL-encoded and multipart text/file form fields take precedence over query fields, then route values.
Repeated values remain ordered. Missing fields leave existing values untouched;
empty strings update string fields and fail numeric conversion. Explicit typed
route null clears pointers, maps and slices. Primitive conversion remains checked;
`Convert` itself has not acquired model binding behavior. Boolean fields accept
checkbox `on`; repeated booleans combine with OR after validating every value.
Comma-separated strings remain literal values rather than implicit lists.

Exported field names match without regard to case. `bind:"alias"` replaces the
wire name; `bind:"-"` excludes a field permanently. `Exclude` uses exported Go
names such as `Address.Secret` and `Children[].ID`, including map values. Strict
updates own the modified paths and commit only after success. Existing nested
objects remain unchanged on failure. `IgnoreErrors` retains invalid field values
while committing successful conversions; syntax, limits, cancellation and
configuration failures remain fatal.

`NoOverwrite` fills Go zero-valued leaves. This deliberately differs from CLR
reference default semantics: empty Go strings are zero values. Indexed bracket
and underscore paths map sorted actual indices into dense slots, retaining
unprovided tails. Repeated primitive lists replace the list by default.
`BodyOnly` selects physical body inputs, including URL-encoded forms, and ignores
query and route input. With no body it makes no update. These are explicit Go
adaptations from Nancy's deserializer-only BodyOnly and empty-string skip rules.

`BindingConfig` defaults to 1 MiB form/query limits, depth 64, 1000 fields and
1000 collection elements. Configure it through `WithConfig`; zero fields receive
defaults. RequestConfig.ParameterLimit also bounds encoded form/query pairs.
The private request scope reads the host body once without closing or replacing
it. Concurrent binds reuse that cache. Cancellation is checked between reads;
arbitrary host readers must cooperate with cancellation or host deadlines.

JSON, XML, multipart and custom binding extensions share the presence and update
policy described below. Nonempty unsupported media produces a binding media error
without reading it. Route/query/form behavior and structured input are covered by
internal and public binding tests; see [milestone acceptance](milestone-04.md).

Whole typed struct values make every exported field present, including zero.
Empty nonnil maps/slices represent present empty containers; typed nil represents
null. Shape clearing is conservative when descendant exclusions or `bind:"-"`
would be erased: existing protected-bearing objects, entries and tails remain,
while supplied editable leaves still merge. Without descendant guards ordinary
empty/null whole-container updates clear the container. This stronger Go
boundary protects nested server-owned fields across structured formats.
Root collection exclusions can use `[].ID`.

TextUnmarshaler runs on a fresh candidate. If its accepted result has exported
model fields or map entries, those results pass through the same presence and
update policy against the old model; a callback cannot replace protected
subtrees wholesale. Recursive NoOverwrite still applies to converted leaves.
Returned cancellation or deadline causes, including wrapped and joined errors,
remain fatal even under IgnoreErrors when the request context itself is live.
The HTTP lifecycle continues to choose its cancellation status from the actual
request context. Physical-body detection uses nil/http.NoBody; zero ContentLength
alone does not discard an unknown-length host stream.

JSON and XML bodies use the same transactional field policy. JSON accepts parsed
`application/json`, `text/json`, and structured `+json` subtypes; XML accepts
`application/xml`, `text/xml`, and structured `+xml` subtypes. Charset parameters
must be UTF-8 or UTF8. This deliberately rejects Nancy's JSON-prefix accident
(`application/jsonp`) and extends Nancy's vendor-only XML suffix selection.
Body fields precede route, query, then physical form fields. `BodyOnly` skips
route/query parsing. Empty or whitespace-only selected bodies supply no model.
JSON null clears nullable values and fails for nonnullable values.

The request scope owns one bounded, cooperative body read. Repeated calls reuse
bytes and build independent model policy state. Changing parser category or its
byte bound after consumption is a configuration error. The host retains ownership
of the body; binding never rewinds, replaces, or closes it. Arbitrary blocking
readers require host deadlines for prompt cancellation.

JSON uses encoding/json v1 names, `,string`, base64 byte slices and fresh custom
UnmarshalJSON/TextUnmarshaler receivers. Numbers retain their original precision;
invalid UTF-8, duplicate object members and canonical case/alias collisions fail.
Unknown subtrees still consume budgets. XML uses Go xml element, attribute,
namespace, XMLName, character data, nested `a>b`, and repeated slice tags. Raw XML
modes such as `innerxml` are unsupported. Ordinary XML map fields require a custom
unmarshaler. XML has no implicit null or xsi:nil interpretation. Directives,
including every DOCTYPE declaration, are fatal; no entity resolver, external I/O,
or charset reader is installed. XML mapping is a Go adaptation rather than CLR
serialization compatibility. These binders do not implement response formatters;
serializer-only configuration flags remain reserved for that later boundary.

Custom results are expanded through common field guards and NoOverwrite rules on
fresh values. `bind:"-"` takes precedence over format tags. Exclusions use Go field
paths, independent of wire names. Ordinary structured-body failures under
IgnoreErrors discard the whole body source; limits, unsafe XML, cancellation,
callback panic and configuration failures remain fatal.

The supported JSON mapping subset requires explicit fields: untagged anonymous
field promotion is rejected as unsupported. JSON map keys must be strings;
interface-valued models are unsupported. Format tag collisions are configuration
errors, even when the conflicting field is absent. XML `any`, `comment`,
`innerxml`, and processing-instruction capture modes are rejected; namespace
matching uses resolved URIs and unqualified attribute tags match unqualified
attributes. Ordinary root XML collections are unsupported; represent them with a
named struct field containing repeated elements or an explicit custom decoder.

Multipart file binding and request resource lifetime are described in [uploads.md](uploads.md).


## Optional binding extensions

`ConfigureBinding(options...) (*Nancy, error)` returns a validated app snapshot.
Register exact model types with `WithModelBinder[T]`, exact media/type pairs with
`WithBodyDeserializer[T]`, exact value types with `WithBindingConverter[T]`, and
one nonbody convention with `WithFieldNameConverter`. Each accepts a nonempty name
and callback; corresponding `Replace...` helpers require the same existing name
and key. Duplicate names or keys fail before requests. No Build or dependency
container is required. Include imports extensions app-wide and rejects conflicts;
receiving app category configuration governs included routes. Captured callback
state remains caller-owned and must support concurrent requests.

```go
app, err := nancy.New("/").ConfigureBinding(
    nancy.WithModelBinder[Login]("login", func(ctx context.Context, in nancy.ModelBindingInput) (nancy.BindingResult[Login], error) {
        name, _ := in.Values["Name"].(string)
        return nancy.BindingResult[Login]{Value: Login{Name: strings.TrimSpace(name)}, Present: true}, nil
    }),
)
```

A model binder receives cloned Method/Header metadata and an owned canonical
Dictionary of merged input, before default field conversion or unmarshal hooks.
It can derive declared fields from bounded unknown fields. Struct keys use Go
names after format tag mapping; unknown keys keep their wire spelling and
canonical collisions fail. Scalars from query/form are strings, repeated scalar
values are []string, actual collections are []any. JSON numbers are json.Number;
JSON objects and nested models use Dictionary. XML modeled text/attribute fields
are strings; mapped nested objects use Dictionary. Unmodeled XML attributes and
raw node modes have no dictionary DSL; use a body deserializer for those shapes.
Primitive and collection roots use the single "$" dictionary entry. BodyOnly with
no supplied body/form skips the model callback; an ordinary header-only binder
can run without input fields. No callback receives the old target or Request.

`BindingResult[T]{Value: value, Present: true}` supplies every exported field,
including zeros. Present=false supplies nothing and does not request fallback.
Whole typed results still pass common exclusions, bind:-, NoOverwrite and shape
caps against the original model. Model binder results and typed body results do
not invoke field converters again. There is no sparse callback result API.

```go
app, err := nancy.New("/").ConfigureBinding(
    nancy.WithBodyDeserializer[Message]("message", "application/x-message",
        nancy.BodyDeserializerConfig{MaxBodyBytes: 4096, MaxDepth: 8},
        func(ctx context.Context, in nancy.BodyBindingInput) (nancy.BindingResult[Message], error) {
            return nancy.BindingResult[Message]{Value: Message{Text: string(in.Body)}, Present: true}, nil
        }),
)
```

Body deserializers receive copied bounded bytes and MIME parameters, sharing the
request's single-read category/limit cache. Media keys are concrete MIME types;
form/multipart cannot be overridden. Unmatched custom media/type rejects before
reading. Custom byte/depth limits default to 1MiB/64; upper bounds are 1GiB/256.
JSON/XML overrides additionally obey category limits and framework syntax, UTF8,
depth/member and XML directive/entity preflight. All returned graphs obey
BindingConfig field/depth/collection caps. Applications own custom decoder
intermediate allocation and CPU behavior; callbacks are trusted code.

```go
app, err := nancy.New("/").ConfigureBinding(
    nancy.WithBindingConverter[SKU]("sku", func(ctx context.Context, in nancy.BindingValueInput) (SKU, error) {
        text, ok := in.Value.(string)
        if !ok { return "", errors.New("expected text") }
        return SKU(strings.ToUpper(text)), nil
    }),
    nancy.WithFieldNameConverter("snake", func(ctx context.Context, field string) (string, error) {
        if field == "display_name" { return "DisplayName", nil }
        return field, nil
    }),
)
```

Field converter input uses the same owned scalar/container representation and a
canonical Field path. Exact *T registration wins at a pointer node; without it,
nonnull pointer traversal may select T. Explicit null does not invoke a pointee
converter. Wholly excluded fields never invoke converters. NoOverwrite suppresses
nonzero scalar leaves, while converted structured containers recursively fill
eligible zero descendants. Converter outputs are decoded and common guarded
application does not recursively invoke converters. Strict body precheck may
attempt conversion before a higher-priority query overrides that value: once per
attempted source value per Bind, cached across precheck and commit.

Naming conventions transform nonbody struct identifier segments only. Declared
bind aliases take priority; map keys, indices, JSON/XML tags and exclusion paths
retain their roles. Transformed collisions fail deterministically.

Callback errors never fall through to another registration. Ordinary body errors
under IgnoreErrors discard the whole body, ordinary model binder errors discard
its whole result, and ordinary field converter errors retain that field. Returned
cancellation/deadline trees and explicit fatal binding errors always reject.
Every non-Abort panic is a sanitized configuration fault, even when its private
cause is cancellation. Only exact native ErrAbortHandler promotes; wrapped Abort
is ordinary. Outward errors retain StageBinding and original errors.Is/As causes.
Body bytes, dictionaries, headers and Exclude slices never alias active policy or
parser caches. Opaque application resources remain borrowed; callbacks must not
concurrently mutate returned containers. Evidence: binding_extensions_test.go and
binding_extensions_public_test.go.

## Host middleware parsing

Outer Request.ParseForm and ParseMultipartForm are supported. Nancy copies
PostForm body values rather than mixed Form query data. Multipart FileHeader
storage belongs to the host: Nancy opens independent readers and closes those
readers on request completion, without RemoveAll or deleting host files. Decoded
size/count limits still apply. Host middleware must enforce transport byte limits
before parsing; Nancy cannot prove the original wire cap after consumption.
The Go HTTP server also performs its own multipart cleanup after the outer handler
returns. Retain files by copying bytes during the request.

Runnable examples for all four extension roles: [examples/binding](../examples/binding/main.go).

## Validation and naming bounds

`BindAndValidate[T]` shares the same registrations as direct `Validate`. Opt-in
`BindValidated` handles expected client failures before business logic; direct
binding/validation helpers preserve caller response policy. See [validation.md](validation.md).
Naming conventions receive one unknown identifier segment. Original depth and index
limits are checked before invoking the convention; returned names must be one Go
identifier, with no dot/bracket/slash/backslash path syntax. Alias/canonical matches
still precede convention calls. See TestBindingNamingRejectsOriginalBoundsBeforeCallback
and TestBindingNamingRequiresOneIdentifierSegment.

XML retained storage is bounded by configured body/depth/field/element caps, but the
current tree copies descendant tokens and raw bytes into ancestors. Retained memory
and token-copy work can therefore grow with body size times nesting depth, rather
than one body-sized buffer. Default body1MiB/depth64 bound this amplification;
raising limits increases it. This remains an explicit limitation, reviewed in the
milestone04 audit; no linear-memory XML claim is made. DTD/directives remain rejected.
