# Nancygx research — working decisions

Updated: 2026-12-16. Temporary discussion document for research issues
[#1](https://github.com/kunjee17/nancygx/issues/1) and
[#2](https://github.com/kunjee17/nancygx/issues/2).

This records agreed direction separately from proposals. It does not close either
issue or make a final router/framework selection. The executable API slices below
are reviewable prototypes, not a complete production/parity claim.

Update after user review: the user authorized an initial executable Nancy-style
hello-world slice, then the Rust greetings scenario. The root Go module now
implements literal/named-capture routes, plain returns, module Before hooks,
independent modules and standard HTTP composition. See
`docs/hello-world-parity.md` for scope and tests. The earlier research notes below
remain a record of open work; they are not a statement that nothing is implemented.

## Agreed selections

| Area | Selection | Boundary |
| --- | --- | --- |
| Developer experience | Nancy's ergonomic, beautiful API is a primary design criterion. | Review everyday examples before settling the internals. Keep module/route declarations, plain returns, parameters, binding and hooks concise. |
| Local automation | Task, with direct Go commands documented underneath. | Compare alternatives in the final research record; no need to maintain four task files. Use sequential task calls under `cmds`, not parallel `deps`, for local checks. |
| Async runtime | Go runtime and goroutines; standard `net`, `time`, channels and `sync`. | No separate Tokio replacement. Concurrency limits, task ownership and cancellation remain explicit responsibilities. |
| Cancellation | Standard `context.Context`. | Cooperative signalling, not forced goroutine termination. Request work and application background work need separate lifetimes. |
| HTTP interoperability | Standard `net/http` handler boundary and middleware composition. | This does not select `ServeMux` as the Nancy route resolver or reproduce every Tower policy. |
| Compatibility reference | Nancy v2.0.0, commit `dbdbe9428caea06c17d34a507c9216fe35abadc4`. | Include inherited behavior retained in that tag; resolve older wiki examples against tagged source/tests. |

User clarification: Nancy's pleasant application API is central to the project.
Minimal dependencies alone are not a sufficient reason to choose a foundation.
Favor a small public surface; evaluate the internal cost needed to support it.

Sources: [Task sequencing](https://taskfile.dev/docs/guide/dependencies/),
[just's role](https://just.systems/man/en/),
[Tokio responsibilities](https://tokio.rs/tokio/tutorial),
[Go goroutines](https://go.dev/doc/faq#goroutines),
[Go context](https://pkg.go.dev/context),
[Tower service and middleware](https://tower-rs.github.io/tower/tower/).

## Missing parts: findings and proposed research

### 1. Route resolution is a real compatibility gap

`ServeMux` supports methods, whole-segment captures and terminal remainder
captures. Its subset-based precedence and registration conflicts are different
from Nancy's candidate ranking. Nancy additionally supports optional/default
captures, constrained captures, composite segments and greedy captures in the
middle of a pattern. Simply translating route strings is insufficient.

Tagged findings:

- `DefaultRouteResolver.Resolve` gathers matches, sorts them, then evaluates
  conditions until one succeeds. Checking a constraint/predicate only inside an
  already selected handler cannot provide equivalent fallback selection.
- `MatchResult.CompareTo` compares route length, then score, then route index
  within the same module. Descending sorting means the greater route index wins
  a same-module tie in this implementation. Cross-module equal results compare
  as equal. Do not assume an older wiki's first-declared rule or promise stable
  cross-module ties without an explicit adaptation decision and fixtures.
- Nancy's default rewrites HEAD to GET even when a HEAD route exists. Its
  `ExplicitHeadRouting` configuration changes that behavior. `ServeMux` instead
  naturally prefers an explicitly registered HEAD route.
- Nancy synthesizes an OPTIONS response with status 200 and an Allow header
  when no OPTIONS route matched. `ServeMux` returns 405 for OPTIONS on a GET-only
  path. Nancy's Allow list comes from matching registered method tries; Go adds
  HEAD for GET. Exact sets and unknown-path OPTIONS need explicit fixtures.
- Nancy URL-decodes the path before trie matching and splits with empty entries
  removed. Go matches escaped paths segment by segment and may redirect cleaned
  paths. Encoded slashes, repeated slashes, case policy and trailing slashes need
  explicit compatibility/security decisions, not silent normalization.

Evidence:
[Nancy resolver](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/Routing/DefaultRouteResolver.cs#L47),
[ranking](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/Routing/Trie/MatchResult.cs#L66),
[trie](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/Routing/Trie/RouteResolverTrie.cs#L67),
[OPTIONS](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/Routing/OptionsRoute.cs),
[routing tests](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/test/Nancy.Tests/Unit/Routing/DefaultRouteResolverFixture.cs),
[constraint fallback tests](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/test/Nancy.Tests/Unit/Routing/ConstraintNodeRouteScoringFixture.cs),
[Go ServeMux](https://pkg.go.dev/net/http#ServeMux).

Next: compare standard HTTP plus Nancy-specific matching, chi plus adapters, and
Gin plus adapters using the same fixture set. Determine whether a third-party
router reduces the necessary code without changing selection semantics or
forcing its context type into the public API. A dedicated matcher is a candidate,
not an agreed selection. Related issues: #9–13, #77–80.

### 2. Response-returning handlers and hooks need an API design

Nancy permits ordinary return values and generic result handlers. Go's
`http.Handler` writes a response directly and has no returned error/result.
These are compatible at the outer boundary, but the inner Nancy API needs a
deliberate conversion layer.

The Go 1.26 method grammar does not allow methods to introduce independent type
parameters. Also, `func(*Context) string` is not assignable to
`func(*Context) any`. A generic top-level registration/helper can infer the
return type; alternatively a method accepting `any` can inspect supported
function signatures at startup. Neither solution should be chosen without
reviewing actual application code.

Alternatives considered: A is now the bounded-signature method-based prototype;
B and C remain unimplemented alternatives. The examples below illustrate shape,
not full handler signatures or a final choice for arbitrary model returns:

```go
// A: concise module method; registration accepts supported function shapes.
// Requires startup signature validation and a dispatch/adaptation strategy.
m.Get("/hello", func() string { return "Hello" })

// B: generic top-level registration; compile-time handler shape checking.
nancy.Get(m, "/hello", func(c *nancy.Context) string { return "Hello" })

// C: method plus generic adapter; explicit but more wrapping at each route.
m.Get("/hello", nancy.Handle(func(c *nancy.Context) string { return "Hello" }))
```

Compare each with a model-returning route, `(T, error)` handler, constrained
parameter, optional/default parameter, bind-and-validate POST, named route,
Before/After/OnError hook and an in-memory test. Evaluate total application
ceremony, compiler diagnostics, startup diagnostics, editor navigation,
request-time reflection/allocation cost and cancellation visibility. Avoid a
combinatorial family of helpers. A custom language/DSL remains unselected.

Evidence: [Nancy Get overloads](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/NancyModule.cs#L142),
[Go methods](https://go.dev/ref/spec#Method_declarations),
[Go type identity](https://go.dev/ref/spec#Type_identity).
Related issues: #4–8, #15, #60, #83.

### 3. Middleware wrapping does not by itself preserve Nancy pipelines

Nancy's engine runs Before or dispatch, assigns the response, runs After, then
prepares the response. Its tests explicitly allow After to replace a response
and require After even when Before short-circuits. A deferred Go wrapper cannot
replace status/headers after an inner handler has already committed them.

Proposal: evaluate response-returning handlers internally, finalize hooks before
writing normal responses, and expose an explicit streaming/raw-handler escape
hatch. Do not buffer every response: that undermines streaming, large files and
upgrades. Define hook/error semantics once output is committed. A panic recovery
policy must distinguish ordinary application errors, panics and
`http.ErrAbortHandler`; server panic recovery alone does not synthesize Nancy's
safe error response. Generic middleware must preserve optional writer abilities.

Evidence: [engine lifecycle](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/NancyEngine.cs#L278),
[After replacement tests](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/test/Nancy.Tests/Unit/NancyEngineFixture.cs#L240),
[Go Handler](https://pkg.go.dev/net/http#Handler),
[ResponseController](https://pkg.go.dev/net/http#ResponseController).
Related issues: #55, #70–72.

### 4. Goroutines need ownership and shutdown rules

Go covers scheduling and network polling, not an application task supervisor.
Request-bound work should follow request cancellation. Application-owned jobs
need an application context, bounded admission, error reporting and a join/drain
policy on shutdown. Goroutines must not retain ResponseWriter after the handler
returns. `Server.Shutdown` does not wait for arbitrary application goroutines or
hijacked connections such as WebSockets.

`x/sync/errgroup` is a candidate for related tasks with shared cancellation and
error propagation, not an agreed dependency or durable job queue. It cancels on
the first error, and Wait joins all tasks. SetLimit bounds active tasks but Go
blocks at admission; this alone is not a complete overload policy.

Choose policies only where required: waiting vs rejecting, queue bound,
cancellation while waiting, shutdown deadline and accounting. Retries need
idempotency/replay rules and should not be a default server behavior.
`http.TimeoutHandler` is unsuitable as a blanket streaming/upgrade solution:
its documentation excludes Flusher and Hijacker support.

Evidence: [request context](https://pkg.go.dev/net/http#Request.Context),
[shutdown](https://pkg.go.dev/net/http#Server.Shutdown),
[errgroup](https://pkg.go.dev/golang.org/x/sync/errgroup),
[TimeoutHandler](https://pkg.go.dev/net/http#TimeoutHandler),
[Tower policies](https://tower-rs.github.io/tower/tower/struct.ServiceBuilder.html).
Related issues: #24, #29, #69. Extra reliability policies are not assumed Nancy
parity requirements merely because Tower offers them.

### 5. Other issue #2 decisions remain open

| Area | Research still needed | Acceptance evidence |
| --- | --- | --- |
| Templates | Compare html/template with maintained runtime engines and an optional compiled Go engine. Reconcile inherited MiniJinja/Askama/Tera wording. | Escaping, layouts/partials, helpers, embedded deployment, cache isolation, syntax migration; no new template interpreter. |
| Diagnostics | Assess slog for logging and optional tracing integration; separate hooks from SDK/exporter requirements. | Route labels, request/error correlation, secret redaction and disabled-cost behavior. |
| Testing | Evaluate standard testing/httptest with Nancy-style helpers. | Concise in-memory examples, cancellation/error tests, real HTTP checks for wire-only behavior. |
| Workflow | Task selected; runner/version policy and recipes still need evidence. | Serial formatting/build/vet/test/race; independent CI jobs; distinguish package/test parallelism from runtime concurrency. |
| Parity ownership | Build source-package inventory and behavior-to-test manifest. | Tagged source/test links, implementing issue, fixture/test target, status, deliberate differences and owner/update rules. |
| Go support | Choose supported release lines and patch-update policy. | Local environment is Go 1.26.8; it passed an installation race smoke test. This is not a final version-support declaration. |

The later roadmap contains Rust/Tower/tooling names copied from another project.
Record proposed Go translations before editing that roadmap; do not interpret
those names as decisions overriding this research.

## Executable evidence and next discussion

The small standalone probe in `research.tmp/` checks ServeMux method defaults,
unsupported Nancy patterns, overlapping routes, explicit HEAD precedence and Go
return-type adaptation. It is research code, not a production router or complete
candidate comparison. Run:

```sh
cd research.tmp
go test -race -p 1 -parallel 1 -v ./...
```

Direct ResponseRecorder HEAD output is intentionally observed, not asserted as
wire behavior: a real net/http server suppresses a HEAD body. The Nancy in-memory
test client will need explicit response-contract tests as well as wire checks.

Current implementation evidence: method-based registration, the hello-world and
guarded greetings composition now run on standard Go HTTP with no external
router. See `docs/greetings-comparison.md` for the API and Rust regression mapping.
Alternative HTTP candidates and the broader proposed handler shapes remain
research, not selected implementations. Remaining deliverables include comparable composition
measurements, binding and error examples, full parity inventory and workflow/CI
execution. Findings above are not a completion claim for either research issue.
