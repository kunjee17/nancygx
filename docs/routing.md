---
governs:
  paths: ['routing*.go', 'testdata/routing-syntax.json']
  shapes: [route-grammar, path-security, matching]
  verify: source
---

# Route syntax and strict paths

`New(prefix)` and `Handle(method, path, handler)` validate declarations at startup.
Prefixes support captures and combine with absolute route paths. Get, Post, Put,
Patch, Delete, Head and Options all call Handle. Registrations remain immutable
snapshots. Query strings never select a route. Existing HEAD/OPTIONS/405 policies,
module identity, state factories and hook ownership apply to every syntax form.

| Declaration | Meaning |
| --- | --- |
| `/{name}` | One nonempty segment |
| `/{name?}` | Optional segment; omission removes the key |
| `/{name?default}` | Optional segment; omission supplies the default string |
| `/{name*}` | One or more nonempty segments, joined by `/` |
| `/g/{name*}/end/{other}` | Greedy capture with literal and capture suffix |
| `/{file}.{extension}`, `/{file}.html` | Composite captures; individual values may be empty |
| `/regex/(?<foo>\d{2,4})/{bar}` | Unanchored segment regex |
| `/^(?:(?<id>videos/\d{1,10})(?:/{0,1}(?<slug>.*)))$` | Whole remainder regex, terminal in the declaration |

Default syntax uses `?`, not `=`. Optional/default segments may occur in the
middle or in module prefixes. A present empty structural segment does not satisfy
a basic/optional/greedy capture. Empty defaults use the optional omission rule.
Greedy suffix alternatives are tried from the earliest suffix position that allows
the complete pattern to match. Optional segments try consumption before omission.
Matches rank by consumed node length, then score, then root-first module order
and later local declaration index. Constraints and predicates participate in
selection before state and hooks; see Selection and application policy below.

Strict paths remain case-sensitive and preserve empty/trailing segments. Requests
split on escaped structural `/`, then decode each segment exactly once and reject
invalid escapes or invalid UTF-8 before module state or hooks. Encoded slash remains
inside its structural segment. `%252F` captures `%2F`. Literal segments and literal
portions of composites compare exact escaped bytes: `file%2Ehtml` does not satisfy
`{file}.html`; `a%2Fb.html` captures `a/b`. Composites match escaped segments and
decode only captured substrings. Regex matches decoded segment data; consequently
`a%2Fb` can satisfy `(a/b)` within a single structural segment. Whole remainder
regex sees decoded segments joined with `/`; it intentionally cannot distinguish a
decoded slash from a structural separator. Original request URI remains available
through Context. This preserves the existing strict security policy rather than
Nancy's source normalization that removes empty segments and defaults to ignoring case.

Regex compiles once with Go regexp (RE2 syntax), without a custom regex engine.
`(?<name>...)`, `(?P<name>...)`, ordinary groups and noncapturing groups work.
Named groups and decimal numbered groups are available in Params; `0` is the whole
match. Numbers follow Go opening-parenthesis order, including named groups, rather
than .NET's separate unnamed/named numbering. Unmatched groups are absent. Numeric
keys are local to each regex segment; earlier segments overwrite later duplicate
numeric keys. Named captures must be unique throughout the combined pattern.
Lookaround, backreferences (including numeric escapes Go could interpret as octal),
and unsupported .NET constructs fail startup with a regex diagnostic.

Declarations are limited to 8192 bytes and 256 structural segments. Matching accepts
up to 2048 request segments and 65536 escaped bytes including segment separators and has a 32768-state-visit
budget plus a 4 MiB cumulative candidate-input budget; exceeding those matching bounds produces a safe 500 before state/hooks.
Failed pattern/path states are memoized to bound optional/greedy alternatives.
Compiled patterns hold no request state. Selection scores are
literal 10000, constrained capture 2000, capture/optional/default/segment regex 1000, composite/remainder regex
100, greedy/root 0; omitted nodes contribute neither length nor score.

Generated modules call the same runtime. Named string argument binding supports
basic whole-segment captures in route paths and module prefixes. New optional,
default, greedy, composite and regex forms work in generated methods accepting
Context (or no capture arguments); read their values from Context.Params. The
generator deliberately does not maintain a second complex grammar parser.

Tagged source: Nancy v2.0.0 at `dbdbe9428caea06c17d34a507c9216fe35abadc4`,
`DefaultRouteSegmentExtractor`, `TrieNodeFactory`, `OptionalCaptureNode`,
`CaptureNodeWithDefaultValue`, `GreedyCaptureNode`, `RegExNode`,
`GreedyRegExCaptureNode`, `CaptureNodeWithMultipleParameters` and
`DefaultRouteResolverFixture`. Tests: `TestNancyRouteSyntaxFromTaggedFixtures`,
`TestGreedyCapturesRequireContentAndPreserveSuffix`, `TestRegexAndPatternValidation`,
`TestCapturedModulePrefixes`, `TestAllHTTPVerbConveniences`,
`TestRoutingSyntaxGolden`, `TestRoutingConcurrentCaptures` and
`FuzzCompositeCaptureRoundTrip`.

## Typed constraints

`/{id:int}`, `/{n:range(1,10)}` and `/{x:custom(arg1,arg2)}` compile
constraints once per segment. Names are ASCII identifiers, matched case-insensitively.
`WithConstraint(name, factory)` registers a new name; `ReplaceConstraint` explicitly
replaces an existing name, including built-ins. Both return immutable module-local
snapshots and recompile local routes. Included modules retain their compiled policy.
Invalid registrations panic with `ErrInvalidRegistration`. `New(prefix)` validates
syntax but resolves custom prefix names on `Handle`, permitting
`New("/{tenant:custom}").WithConstraint(...).Get(...)`.

`Context.RouteValues` is a request-owned dictionary of typed results; unconstrained
captures remain strings. `Params`, `Context.Param` and `Param[string]` preserve the
original decoded strings. `Param[T]` returns an assignable typed result first,
otherwise performs checked primitive conversion of that result. Missing/null values
retain distinct errors; `Convert` remains primitive-only. Decimal, GUID and Version
are immutable value types; `Decimal.Rat()` returns an independent rational copy.

| Constraint | Captured type and matching |
| --- | --- |
| int / long | int32 / int64, signed base10, surrounding whitespace, no exponent/fraction |
| min(n), max(n), range(min,max) | int32, inclusive signed32 bounds |
| bool | bool, whitespace and case-insensitive true/false only |
| alpha | string, Unicode BMP letters; astral UTF16 surrogate pairs fail |
| minlength(n), maxlength(n), length(n), length(min,max) | string, UTF16 code-unit counts; length(n) means maximum n, inclusive 0..n |
| decimal | Decimal, exact invariant sign/whitespace/group comma/decimal dot, 96-bit coefficient, scale at most28 after trailing-zero removal |
| guid | GUID, N/D/B/P/X forms, canonical lowercase D-format String |
| version | Version, 2–4 nonnegative int32 components; absent Build/Revision=-1; no SemVer suffix |
| datetime, datetime(format) | time.Time, deterministic layouts described below |

Decimal never passes through float64. Values requiring .NET decimal rounding are
rejected rather than losing precision: 79228162514264337593543950335 and 1e-28
(written without exponent) fit; the next integer or excess nonzero scale fail.
Length bounds are nonnegative and all intervals must be ordered at startup.

Datetime without a format accepts RFC3339 (including fractional seconds/numeric
offsets), yyyy-MM-dd and the tagged yyyy-MM-dd hh:mm:ss fixture. Unzoned dates
use UTC; numeric offsets are preserved. For the tagged layout only, a literal
plus separator is interpreted as a space; other captures retain plus as data.
Formatted dates accept yyyy/yy, MM, dd, HH/hh, mm, ss, f through fffffff, tt,
z/zz/zzz, quoted literals and backslash escapes. Unknown letter tokens fail
startup. Whitespace, slashes and colons inside format parentheses are supported.
This deterministic subset replaces the source process-culture breadth; custom
constraints or ReplaceConstraint provide application-specific culture policy.

Composite constraints work (`/{file:alpha}.{extension:length(3)}`), score100,
and validate individual decoded captures with typed RouteValues. Optional/greedy
constraints and chained constraints are unsupported and rejected at startup.

A factory receives a copied argument slice and runs exactly once per constrained
capture per compilation. It returns `RouteConstraint func(string) (any,bool,error)`.
A false match allows another route; matched nil is a present typed null. Callback
errors/panics yield an empty safe500 before state/hooks; submitted values and errors
are never echoed. `http.ErrAbortHandler` retains native propagation. Factories that
panic, fail or return nil produce actionable startup panics. Callbacks may execute
concurrently during selection, including for nonselected routes: they must be pure
or caller-synchronized. Callback/model objects remain caller-owned; dictionaries
never leak between requests/branches. Existing work bounds constrain framework
matching, but cannot promise an arbitrary callback execution deadline.

Evidence: `routing_constraints_test.go`, `nancytest/constraints_test.go` (including a
runnable typed decimal example); tagged `Routing/Constraints/*`,
`ConstraintNodeRouteResolverFixture` and `Trie/Nodes/CaptureNodeWithMultipleParameters`.

Generator boundary: directive paths remain one whitespace-delimited argument.
Context-based generated methods support built-in constrained routes and formats
without spaces (including yyyy-MM-dd and constrained composites). Space-containing
formats, even quoted spaces, require handwritten runtime registration; custom names
that need WithConstraint registration also require handwritten registration. The
generator retains its existing directive parser and startup validation.


## Selection and application policy

Matches rank by consumed node length, then score, then module order and later
local declaration index. Root module wins equal cross-module ranks; included
modules follow first Include order. Explicit module IDs are logical identities;
anonymous clones retain their origin identity. Only the winner creates state
and runs Before hooks. Conditions run in rank order with request, Route, Params
and RouteValues available, before module state. False permits the next candidate;
all false returns 404. Errors and panics return empty 500; ErrAbortHandler propagates.

```go
app := nancygx.New("/").
    Get("/item/{id}", func() string { return "fallback" }).
    Get("/item/{id}", func() string { return "special" },
        nancygx.When(func(c *nancygx.Context) (bool, error) {
            return c.Params["id"] == "special", nil
        }))
```

Handle and seven verb helpers now accept trailing RouteOption values. Ordinary
calls remain compatible; their method-value function types now include a variadic
RouteOption parameter. Nil, duplicate conditions and zero options panic with
ErrInvalidRegistration. Conditional overlaps are intentional; unconditional exact
or basic-shape duplicates require WithRouting(RoutingConfig{AllowOverlaps:true}).
RouteConflicts returns copied static diagnostics, not full regex intersection analysis.

RoutingConfig is an immutable application snapshot. StrictPath is the zero policy:
case sensitive, structural trailing empties and escaped ASCII origin preserved.
IgnoreCase enables Unicode simple case folding for literal and composite literals;
regex routes remain case sensitive unless their expressions use inline flags.
NancyPath opts into one whole-request-path decode, removal of empty segments,
and request plus to space conversion. Declarations are path data: a literal `+`
stays plus in both pure literals and composites. Thus `/pre+{x}` matches
`/pre%2Babc` with capture `abc`, while `/pre+abc` does not match that template.
Inside captures, raw request `+` becomes space and `%2B` becomes plus. Literal
fragments are represented according to policy before regex quoting, so decoded
parentheses, brackets and other punctuation remain literal. This merges encoded separators and slash spellings: consider
upstream authorization and proxy policy before enabling it. RawURI stays original.
HTTP method names retain Go exact matching, adapting Nancy OrdinalIgnoreCase keys.
Use existing New(prefix), Include, ExpandPath and http.StripPrefix for mounting.

WithMatcher and WithResolver callbacks must be pure and concurrency safe.
Matcher receives each registered candidate and a reentrant MatchNext bound to its
startup pattern; results contain owned maps and bounded Length/Score. Resolver
receives copied ranked candidates and returns their index or -1. Framework checks
bounds, evaluates the chosen condition and re-resolves after removing false
candidates, at most once per candidate. Neither callback can inject handlers or
bypass state, Before hooks or response finalization. Returned maps are copied;
mutable objects stored inside typed Values remain caller-owned. Malformed paths
are rejected before callbacks. Callback errors/panics produce empty 500; exact `http.ErrAbortHandler`,
whether returned or panicked by matcher, resolver or predicate, propagates as the
native abort panic. Wrapped errors retain ordinary error handling. Conditions are not evaluated to generate OPTIONS or Allow. Requested
method matches are checked first, avoiding unrelated-method constraint failures.

Compiled method buckets, owner ordinals and policy patterns belong to each immutable
application. Registration, Include, WithID, routing policy and constraint replacement
rebuild them at startup; no request-result cache or first-request initialization
exists. Clone, Before and WithState safely share immutable indexes while dispatch
reads current route state/hooks. Receiving application policy governs all included
modules; constraints retain their originating module's compiled callbacks.

## Typed route metadata

`Named("read")`, `Description("Read item")` and `WithMetadata(value)` are route
options. Names are ordinal, case sensitive, nonempty UTF-8 identifiers without
whitespace/control characters, at most256 bytes. Descriptions allow whitespace
but no controls, at most8192 bytes. Duplicate name/description/type options fail
registration with ErrInvalidRegistration. `Metadata[T](route)` retrieves an exact
type key; `route.Metadata.Lookup(reflect.TypeFor[T]())` returns a presence-aware
Value. Explicit `WithMetadata[MyInterface](value)` registers an interface key.
There is no conversion or interface search. Nil and typed nil route values fail.

`WithMetadataModule(MetadataModule{ModuleID: "items", Type: optionalType,
Routes: map[string]MetadataFactory{"read": factory}})` attaches factories to an
existing explicit local or included module. Names may refer to future routes;
matching is scoped to that module across verbs. Factories run once for each
matching route during attachment/new route registration; WithID recompiles local
metadata with its new identity. Routing/head/hook/state setters and inspection
never run factories. Unknown names never invoke them. Nil factory results omit
metadata; errors/panics fail startup. Explicit Type requires assignability and
uses that exact key. Duplicate providers or resulting keys fail rather than replace.

Routes, Modules, Context.Route, extension candidates and conflict diagnostics expose
the same template metadata. Route remains comparable. Containers and private stores
are immutable snapshots; arbitrary stored objects and factory captures remain
caller-owned and synchronized. No reflection deep copy or CLR assembly scanning
is provided. Explicit IDs replace CLR namespace association. Negotiation return-type
metadata is outside this core routing contract.

Unformatted datetime accepts deterministic ISO dates/RFC3339 and a24-hour
`2006-01-02 15:04:05` timestamp. Both04 and16 hours are accepted. Ambient culture
and unrestricted .NET TryParse formats are deliberately outside this adapter.
