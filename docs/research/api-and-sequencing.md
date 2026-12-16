# API review and sequencing

The baseline is ordinary Go modules, explicit app composition and the standard
HTTP boundary. The current bounded method API accepts plain string/Response
returns and validates supported signatures at startup. The optional annotated
Go generator emits wrappers over the same runtime; generated calls get compiler
checking and source navigation. It saves repeated capture plumbing, but adds a
generation freshness obligation. A standalone DSL and runtime reflection over
arbitrary model methods are rejected for now: the reviewed examples do not
justify another language or an unbounded handler contract.

Current executable module/app/context/test usage:

```go
module := nancy.New("/hello").Get("/{name}", func(c *nancy.Context) string {
    name, _ := c.Param("name")
    return "Hello " + name
})
app := nancy.New("/").Include(module)
request := httptest.NewRequest(http.MethodGet, "/hello/Ada", nil)
response := httptest.NewRecorder()
app.ServeHTTP(response, request)
if response.Code != http.StatusOK { t.Fatal(response.Code) }
```

See [composition](../../examples/composition/app.go) and
[generated source](../../examples/generated/zz_nancy.gen.go) for runnable forms.
Dependencies belong in module factories/closures; requests expose the standard
request context for cancellation. Avoid process-global mutable request state.
Typed capture conversion is current; model binding remains proposed for milestone04:

```go
id, err := nancy.Param[int](c, "id")
if err != nil { return nancy.Text("invalid id").WithStatus(400) }
// Proposed milestone04 bind helper; missing and invalid values remain explicit errors.
input, err := nancy.Bind[CreateUser](c)
```

Named route/metadata/predicate declarations need review against actual milestone
02 fixtures before fixing syntax. Generic free functions can provide compile-time
conversion types; Go methods cannot introduce independent type parameters. Keep
ordinary method registration and optional generated wrappers usable together.
Arbitrary model returns, missing/default captures and complete After/OnError
semantics remain future work rather than implied features of these sketches.

## Testing decision

| Option | Benefit | Cost and decision |
| --- | --- | --- |
| Standard `testing` and `httptest` | No dependencies, table-driven cases, in-memory handlers and real HTTP servers | Default. Recorder output does not prove wire HEAD/upgrade behavior; use real servers for those contracts. |
| [testify assertions](https://github.com/stretchr/testify#assert-package) | Familiar assertion messages and optional require helpers | Optional in downstream apps; not needed for root research tests. Adds dependency/API surface without changing HTTP semantics. |
| Nancy-style client/helper | Concise request setup and repeated response assertions | The current `nancytest` helper over `http.Handler`; preserve access to request, recorder and context. Shared current contracts live in `internal/exampletest`; do not invent another dispatcher or hide cancellation/errors. |

Primary standard references: [testing](https://pkg.go.dev/testing),
[httptest](https://pkg.go.dev/net/http/httptest). Keep success, rejected input,
error, cancellation and concurrency tests at the behavioral boundary. Use fuzzing
for parser round trips and malformed input. Test compile/startup errors at the
appropriate stage rather than pretending dynamic registration is compiler checked.

## Research sequencing into milestones 01–04

1. **01 core application/test harness:** explicit module identity/factories,
   deterministic registration, context lifetime and response conversion. Preserve
   hello/composition contracts; add external-package and malformed-signature tests.
   The [parity inventory](parity.md) owns the mapping from each family to issues.
2. **02 routing/modules:** use 01's registration/context before implementing Nancy
   matching, typed/optional/greedy captures, constraints, predicates, ranking,
   HEAD/OPTIONS/405 and names/metadata. Adaptation tests must exercise competing
   candidates and rejected requests, not just selected-handler happy paths.
3. **03 Lifecycle, configuration and composition (#69–75):** build on 01 core
   composition/context and 02 routing. Plan immutable component configuration and
   overrides before startup/teardown, extension catalogs and dependency lifetimes;
   then define ordered global/module Before/After/OnError hooks, status/error
   handling and cancellation/timeout cleanup. Verify startup failure cleanup,
   configuration and request isolation, hook short circuits/order and safe error
   responses, retaining standard middleware composition. These lifecycle contracts
   precede binding so later invalid-input paths can use the same error handling.
4. **04 Model binding and validation (#61–68):** build on 01 context, 02 captures
   and 03 configuration, lifecycle/error and cancellation contracts. Plan route,
   query and form precedence, missing/empty values, nested collections and conversion
   errors; then JSON/XML and multipart limits/cleanup, binding policies, extension
   selection and composed validation. Review proposed typed helpers against real
   app examples; test malformed/adversarial payloads, protected-field exclusions,
   validator failures and that invalid input cannot execute handler side effects.
   These are implementation criteria for later milestones, not current features.

Template adapters and optional observability stay separately scoped to their
implementation milestones. Research decisions remain reviewable; completing a
research matrix does not implement its planned rows.

## Inherited mechanism checks translated to Go

| Rust mechanism/check | Go adaptation and verification |
| --- | --- |
| Tokio executor | Single Go runtime, goroutines, channels and context; test cancellation and owned shutdown, bound admission explicitly. |
| Tower Service/readiness/layers | `http.Handler` middleware boundary; verify order/pass-through/upgrades. Readiness/backpressure policies need explicit host contracts, not an assumed automatic equivalent. |
| Cargo workspace/build | Separate Go modules; serial `go build -p 1 ./...` in each. Root wildcard does not traverse nested modules. |
| rustfmt | `gofmt -l .` checked for both exit status and output; durable fake formatter regression. |
| Clippy warnings denied | `go vet -p 1 ./...` plus compiler checks; no claim these analyzers cover identical rules. |
| nextest and doctests | `go test -p 1 -parallel 1 ./...`; executable examples are Go tests/examples; run race separately and fuzz smoke explicitly. |
| coverage-backed cargo crap 30 | Pinned isolated go-crap v0.5.1; atomic cross-package coverage, pessimistic missing coverage, fail above 30. Production code is not broadly excluded. |
| Rust macros | Optional comment generation produces ordinary Go calls into one runtime; generation freshness and compile/startup validation tests. |
| MiniJinja/Askama/Tera | [Template comparison](supporting-foundations.md): html/template default, optional Jet runtime/templ compiled roles; no exact SSVE syntax claim. |

The repeatable local/CI command is `sh scripts/quality/check.sh` (also `task check`).
Both CI setup steps resolve the latest patch in their supported line. Local
validation uses installed Go 1.26.8 only; CI is responsible for 1.26.x/1.27.x.
