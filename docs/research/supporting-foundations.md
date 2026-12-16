# Views, diagnostics and Go support

Milestone 00 decision for [issue #2](https://github.com/kunjee17/nancygx/issues/2).
Use `html/template` for runtime views and `log/slog` for structured logs. Use
templ for the optional compiled-component role. Jet is the candidate for the
optional inheritance-oriented runtime integration. OpenTelemetry belongs in a
separate adapter, with the host application owning its SDK and exporters. The
executable evidence lives in [the isolated research module](../../research/support/).

## Template engines

| Engine | Composition, deployment and reuse | Escaping and dependencies |
| --- | --- | --- |
| `html/template` | `define`, `template` and `block` cover named partials and layout slots. Parse trusted files through `ParseFS` and use `embed.FS` for single-binary deployment. A base template can be cloned and extended with page-specific definitions before any execution. | Contextual escaping covers HTML text, attributes, URLs, JavaScript and CSS in supported template contexts. The Go distribution supplies the package and its security fixes. [Package reference](https://pkg.go.dev/html/template), [layout examples](https://pkg.go.dev/text/template#example-Template-Block) |
| templ v0.3.1118 | `templ generate` produces Go components with typed parameters. Component calls and child slots compose layouts and partials. Build generated Go into the binary. The generator and runtime should use the same pinned release when adopted. | Escapes dynamic strings and sanitizes dynamic URLs in recognized attributes such as `href`. Other attributes may require an explicit `templ.URL` call. The compiled route adds a development tool and an application runtime dependency. The reviewed tag declares Go 1.26.0. [Release](https://github.com/a-h/templ/releases/tag/v0.3.1118), [module](https://github.com/a-h/templ/blob/v0.3.1118/go.mod), [attributes](https://templ.guide/syntax-and-usage/attributes/), [component composition](https://templ.guide/syntax-and-usage/template-composition/) |
| Jet v6.3.3 | Native `extends`, `block` and `include` provide layout inheritance. `embedfs.NewLoader` reads embedded sources. A `Set` caches parsed templates by default, and `InDevelopmentMode()` re-reads them. | The default writer applies `template.HTMLEscape`. The same writer handles each interpolation, so it cannot select escaping or filtering based on HTML, URL or JavaScript context. The reviewed tag declares Go 1.16 and adds Jet and its `fastprinter` dependency. [Release](https://github.com/CloudyKit/jet/releases/tag/v6.3.3), [module](https://github.com/CloudyKit/jet/blob/v6.3.3/go.mod), [set implementation](https://github.com/CloudyKit/jet/blob/v6.3.3/set.go), [embedded loader](https://github.com/CloudyKit/jet/blob/v6.3.3/loaders/embedfs/loader.go) |

The embedded standard-library fixture renders a layout plus a named partial,
preserves the original layout's fallback after cloning, and shares a parsed
template across concurrent renders with distinct models and writers. Its URL
fixture replaces an unsafe scheme with `#ZgotmplZ`. A second fixture checks
escaping in HTML text, an attribute, a URL query value and a script expression.
The generated templ component also rejects the unsafe URL and composes the link
inside a layout. The Jet fixture escapes the link's text and leaves the same URL
scheme in `href`; its cache probe verifies source replacement is visible with
development mode enabled. These tests compare behavior and leave throughput,
allocation and binary-size rankings unmeasured. [Standard-library fixtures](../../research/support/views_test.go),
[templ fixture](../../research/support/components/card_test.go),
[Jet fixtures](../../research/support/jet_test.go)

Plan to keep parsed templates in an application-owned set, indexed by trusted
view identity and any source variants such as locale. Keep models and request
values per render. In production, prepare template sets before serving. A future
development reload should build and validate a fresh set before publishing it.
Template authors and registered functions are trusted application code. Pass
request data as ordinary values and reserve `template.HTML`, `template.URL` and
other escaping overrides for values with an explicit trust boundary. The Jet
adapter will need explicit URL validation and documented context restrictions
before exposing dynamic attributes to users. [Template security model](https://pkg.go.dev/html/template#hdr-Security_Model)

The standard-library probe verifies writer errors propagate and rendering can
leave partial output on evaluation errors. For whole HTML responses, render to
a request-local buffer with a configurable output limit before committing HTTP
headers. Record an allowlisted error category and return a generic response on
failure. A byte limit bounds rendered output, while template evaluation can still
consume CPU or call a function that ignores cancellation. `html/template` and Jet
take a writer at execution; templ also takes a context, and callbacks and I/O
must cooperate with it. [ExecuteTemplate](https://pkg.go.dev/html/template#Template.ExecuteTemplate),
[Jet Execute](https://github.com/CloudyKit/jet/blob/v6.3.3/exec.go),
[templ component contract](https://templ.guide/core-concepts/components/)

### Migration from inherited engine roles

| Inherited role | Go direction and syntax migration |
| --- | --- |
| MiniJinja runtime templates | Use `html/template`. Port Jinja loops to `range`, includes to named `template` calls, and layout overrides to `block` plus page-specific `define` on a cloned base. |
| Askama compiled templates | Use optional templ components with typed Go parameters. Port layout inheritance to component calls and children. Generate with the upstream CLI. |
| Tera optional runtime integration | Use Jet as the candidate for native inheritance and includes. Port `extends`, blocks, includes, expressions and filters to Jet's grammar. Adapt the optional issue's behavior tests to Jet before committing to an adapter. [Issue #14](https://github.com/kunjee17/nancygx/issues/14) |
| Nancy SSVE legacy syntax | Port `@Model` to field actions, `@Each` to `range` and `@Master` to named layouts. Exact legacy syntax remains deferred. [Nancy 2.0.0 SSVE](https://github.com/NancyFx/Nancy/tree/v2.0.0/src/Nancy/ViewEngines/SuperSimpleViewEngine), [issue #81](https://github.com/kunjee17/nancygx/issues/81) |

Compatibility targets Nancy's view lookup, model handoff, partial/layout
composition, HTML responses and cache behavior. Each engine retains its own
grammar and its own undefined-value and escaping rules. Those contracts belong to
the view milestone, with fixtures covering unknown views, malformed sources,
output limits, error redaction and request isolation. [View rendering issue](https://github.com/kunjee17/nancygx/issues/53)

## Diagnostics

These choices are for future diagnostics work. The prototype converts handler
errors and ordinary recovered panics to HTTP 500 responses without emitting an error log
(`http.ErrAbortHandler` is re-panicked for standard server abort handling)
or a request completion record. [Handler invocation](../../handler.go),
[HTTP dispatch](../../nancy.go), [diagnostics issue](https://github.com/kunjee17/nancygx/issues/22)

Go's `log` package is sufficient for human-readable messages with timestamps and
prefixes. With `Printf`, applications define how to encode, parse and filter
request fields. `slog` supplies structured attributes, severity levels and text
or JSON handlers in the standard library. This gives hosts queryable request
fields and configurable output with the same module dependency footprint as
plain logging. [log](https://pkg.go.dev/log), [log/slog](https://pkg.go.dev/log/slog)

One completion record can show a service's HTTP status and total latency.
Distributed traces use related spans to show time spent in individual operations
and downstream services. Exported tracing also adds adapter, SDK and exporter
packages, configuration for propagation and sampling, and a destination to
operate or provision. The host must manage export failures and flush pending
telemetry at shutdown. Those costs make OpenTelemetry opt-in for hosts that
need cross-service timing and causal relationships. [OpenTelemetry traces](https://opentelemetry.io/docs/concepts/signals/traces/),
[Go exporters](https://opentelemetry.io/docs/languages/go/exporters/)

Use a host-supplied `*slog.Logger`, with the Go default logger as the fallback.
The host chooses level, output and handler format. Derive a request logger with
`Logger.With` and attach only fields allowed for that request. Use context-aware
log methods and keep global logger configuration under host control. The standard
handlers provide text and JSON output. `ReplaceAttr` supports host-specific
filtering of individual attributes. [log/slog](https://pkg.go.dev/log/slog)

- Emit one request completion record with method, matched route pattern when
  available, status, elapsed time and a generated or validated request ID. Attach
  valid trace/span IDs when a tracing adapter is active. Use an omitted or fixed
  value for unmatched routes. Metrics labels use the matched pattern and bounded
  method/status values. Keep request IDs and trace IDs in logs and spans.
- Allowlist metadata at collection. Omit request/response bodies, URLs, queries,
  raw paths and route values, headers (including `Authorization`, `Cookie` and
  `Set-Cookie`), credentials, identities and remote addresses from defaults.
  Use classified errors in server logs and safe public messages on failure.
  A handler option can add another filter, but it cannot reliably find secrets
  already embedded in strings or arbitrary serialized objects.
- Add tracing and metrics later through optional middleware or another external
  adapter. Pass the request context through instrumented calls and scope span
  lifetime to the operation. Accept host-supplied providers and propagators.
  OpenTelemetry Go v1.48.0 provides APIs and a no-op provider. SDK initialization,
  sampling, exporters, endpoints and flushing are application choices. The
  standard-library logger should work independently of the adapter.
  [OpenTelemetry Go release](https://github.com/open-telemetry/opentelemetry-go/releases/tag/v1.48.0),
  [instrumentation guide](https://opentelemetry.io/docs/languages/go/instrumentation/),
  [HTTP metric attributes](https://opentelemetry.io/docs/specs/semconv/http/http-metrics/)

## Go release support and runtime ownership

Support the latest patch of the two Go release lines maintained upstream.
On 2026-12-16 those were 1.26.12 and 1.27.5. The root module's `go 1.26`
directive sets the minimum language version. Move the CI matrix and that minimum
together when retiring a release line. Rebuild and redeploy binaries after Go
security updates because they include Go runtime and standard-library code.
Check optional modules and tools against the Go vulnerability database and
update their pins independently. The local probes used the installed Go 1.26.8
and exercise behavior on that patch only.
[Go release policy and patch history](https://go.dev/doc/devel/release#policy),
[Go vulnerability management](https://go.dev/doc/security/vuln/)

The CI configuration uses `1.26.x` and `1.27.x` to select the supported
lines. Both setup steps set `check-latest: true` so a compatible older patch in the
runner tool cache cannot satisfy the latest-patch policy. `cache: false` disables the action's build and
module dependency caching. This cache setting does not control Go patch selection.
[CI workflow](../../.github/workflows/go.yml),
[setup-go version resolution](https://github.com/actions/setup-go/blob/v7.1.0/docs/advanced-usage.md#check-latest-version),
[setup-go dependency caching](https://github.com/actions/setup-go/blob/v7.1.0/README.md#caching-dependency-files-and-build-outputs)

- Go provides the scheduler, network polling and garbage collector. Use
  `net/http` handlers and `context.Context` for request work. Define readiness
  and overload admission in terms of host startup state and bounded resources
  such as queues and connection pools. The standard handler contract has no
  Tower readiness handshake and Nancygx needs no separate Tokio-style executor.
  Tune memory, deadlines and concurrency at the application and deployment
  level. Go's garbage-collector memory limit is soft. [Go runtime source notes](https://go.dev/src/runtime/HACKING.md),
  [garbage collector guide](https://go.dev/doc/gc-guide)
- Pass `r.Context()` to request-owned work. Go cancels it on client disconnect,
  HTTP/2 request cancellation or handler return. Any goroutine spawned for the
  request should observe that context and be joined before returning. Use
  context-aware I/O, deadlines and bounded concurrency. Cancellation signals
  work to stop and cannot forcibly terminate a goroutine or make blocking code
  cooperate. Use the response writer only while `ServeHTTP` is running.
  [Request.Context](https://pkg.go.dev/net/http#Request.Context),
  [ResponseWriter](https://pkg.go.dev/net/http#ResponseWriter),
  [context package](https://pkg.go.dev/context)
- Work intended to outlive the request belongs to the application. Copy only the
  job inputs it needs into a bounded queue, use a host-owned lifecycle context and
  give each job a deadline. During shutdown, stop admission, drain or cancel
  jobs according to the owner's policy, and join workers within a deadline.
  `http.Server.Shutdown` drains HTTP connections and does not join detached
  goroutines or wait for hijacked connections such as WebSockets. The host owns
  protocol-specific close and wait behavior, and flushes telemetry after the
  operations producing it finish. [Server.Shutdown](https://pkg.go.dev/net/http#Server.Shutdown),
  [RegisterOnShutdown](https://pkg.go.dev/net/http#Server.RegisterOnShutdown)

## Reproduce the probes

Run the following serially in `research/support`. The pinned generator command
refreshes the checked-in component when the `.templ` source changes. The race
run requires CGO and a C compiler. The root module's tests skip nested modules.

```sh
go run -p 1 github.com/a-h/templ/cmd/templ@v0.3.1118 generate -path components
go vet -p 1 ./...
go test -p 1 -parallel 1 -count 1 ./...
go test -race -p 1 -parallel 1 -count 1 ./...
```
