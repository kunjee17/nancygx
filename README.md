# Nancygx

A Nancy-inspired Go API, starting with a small executable slice so we can review
the developer experience before expanding the framework. It uses the Go runtime
and `net/http`, with no external dependencies. No third-party Go framework is
wrapped underneath it.

The complete hello-world application is:

```go
package main

import (
    "log"
    nancy "github.com/kunjee17/nancygx"
)

func main() {
    log.Fatal(nancy.New("/").
        Get("/", func() string { return "Hello, world!\n" }).
        Run("127.0.0.1:3000"))
}
```

With Go 1.26 or newer:

```sh
go run ./examples/hello
curl -i http://127.0.0.1:3000/
```

Expect status 200, `Content-Type: text/plain; charset=utf-8`, and
`Hello, world!` followed by a newline. The root route matches only `/`;
`/missing` returns 404. POST `/` returns 405 with `Allow: GET`.

## Modules and ordinary Go dependencies

Modules own their prefix. Include independently defined modules without rebasing
them under the receiving module:

```go
greetings := nancy.New("/greetings").
    Get("/hello/{name}", func(c *nancy.Context) string {
        return "Hello, " + c.Params["name"] + "!\n"
    })

app := nancy.New("/").
    Get("/", func() string { return "Home\n" }).
    Include(greetings)
```

`Context` exposes decoded `Params`, the standard request and selected route
metadata. `c.Param("name")` returns `(value, found)` when missing values matter.
Cancellation uses `c.Request.Context()`. Closures capture normal Go dependencies; no container
or framework-specific state extractor is required. Shared mutable dependencies
must be concurrency-safe.

The [composition example](examples/composition/app.go) shares an atomic visit
counter between a guarded greetings module and an open stats module. Its tests
exercise the same application factory used by the executable:

```sh
go run ./examples/composition
curl -i http://127.0.0.1:3000/greetings/hello/Nancy
curl -H 'X-Demo-Key: nancy' http://127.0.0.1:3000/greetings/hello/Nancy
curl http://127.0.0.1:3000/stats/
```

Registration returns a new immutable snapshot. **Keep the returned value**:
`app = app.Get(...)`. Chaining does this naturally. Extending a snapshot never
changes the original or a module that already included it.

## Module Before hooks

Before hooks return an optional response: `nil` continues, while a response skips
the remaining hooks and handler. This guard belongs only to its own module:

```go
greetings := nancy.New("/greetings").
    Before(func(c *nancy.Context) *nancy.Response {
        if c.Request.Header.Get("X-Demo-Key") != "nancy" {
            return &nancy.Response{StatusCode: http.StatusForbidden}
        }
        return nil
    }).
    Get("/hello/{name}", func(c *nancy.Context) string {
        return "Hello, " + c.Params["name"] + "!\n"
    })
```

Hooks run in registration order after route selection and capture validation.
They apply to routes declared before or after the hook. Included modules retain
their own hooks; parent hooks never become application-global hooks implicitly.
404, 405 and automatic OPTIONS responses do not run module hooks. A hook panic
becomes an empty 500; `http.ErrAbortHandler` propagates. There are no After or
OnError hooks yet. The demo key is a request guard, not an authentication system.

See the [Rust/Go greetings comparison](docs/greetings-comparison.md).

## Optional generated modules

The same greetings behavior can be expressed as ordinary typed methods with
comment-driven registration:

```go
//nancy:module /greetings
type Greetings struct { Visits *atomic.Uint64 }

//nancy:get /hello/{name}
func (g *Greetings) Hello(name string) string {
    return fmt.Sprintf("Hello, %s! Visit %d.\n", name, g.Visits.Add(1))
}
```

`nancygen` generates `(*Greetings).Module()` for use with `Include`. Add
`//nancy:before` to a normal context/optional-response method for the guard. The
builder is independent of this tool, and generated files use its existing APIs.

```sh
go generate ./examples/generated
go run ./examples/generated
```

Both example styles run the same shared greetings contract. See the
[generator guide](docs/generator.md) for supported declarations, source diagnostics,
checked-in generated output and the `-check` command. Generation is explicit;
normal builds work from the committed output.

## Handler and response contract

Handlers take no arguments or one `*nancy.Context`, and return one of:

- `string`: UTF-8 plain text.
- `[]byte`: binary content.
- `nancy.Response`: explicit status, headers and bytes.
- `(string, error)` or `(nancy.Response, error)`: a returned error produces an
  empty 500 response without exposing error details.

For example:

```go
app = app.Post("/queue", func() nancy.Response {
    return nancy.Text("Queued").WithStatus(202).WithHeader("X-Example", "nancy")
})
```

The method accepts `any` so these function shapes share one concise registration
API. Invalid/nil handlers, malformed paths and duplicate/ambiguous method/path
pairs panic during registration. This is an explicit prototype tradeoff:
signature checking is at startup rather than compile time. Named function types,
arbitrary model returns and other signatures are not supported yet. Requests use
typed function calls; reflection is used only to reject nil functions at startup.

Headers are copied during dispatch; bodies are not modified. A handler returning
shared byte slices or header maps must not mutate them concurrently. Invalid
status/header metadata becomes an empty 500. Informational responses and streaming
are outside this materialized-response API. Handler panics produce an empty 500;
the standard `http.ErrAbortHandler` sentinel propagates. Error hooks and structured
diagnostics are future work; errors are not yet logged by this package.

## Standard HTTP composition

`*nancy.Nancy` implements `http.Handler`. Standard middleware and application-owned
servers work directly:

```go
server := &http.Server{Addr: ":3000", Handler: middleware(app)}
```

`Run` is a small convenience host with a five-second read-header timeout. For
graceful shutdown, TLS and other server policies, own the `http.Server` lifecycle.
No extra goroutine or async runtime is needed around normal handlers.

## Tests and local workflow

Task is the selected runner. With Task installed, run `task check` or `task hello`.
The same serial checks can be run directly:

```sh
go build -p 1 ./...
go vet -p 1 ./...
go test -p 1 -parallel 1 ./...
go test -race -p 1 -parallel 1 ./...
```

`task check` also validates formatting and verifies that generated output is
current without changing it. CI independently verifies Go 1.26/1.27 and runs race,
coverage and fuzz checks. [Project workflow](docs/architecture.md) records the
one-branch-per-milestone approach and the evidence needed before closure.

`task fmt-check` checks formatting; `task coverage` produces a coverage report.
The formatting recipe uses POSIX shell commands. Windows portability and CI
execution remain part of the workflow research.

Tests port the initial Rust hello-world contract and relevant module/response/
method scenarios from the local `../nancyrx` project. Both direct in-memory
dispatch and a real loopback HTTP connection are tested. See the
[first-slice parity record](docs/hello-world-parity.md) for exact mappings and
remaining work. The separate `research.tmp/` module retains the exploratory
ServeMux probes; it is not part of the application implementation.

## Current boundaries

This is an API review slice, not a complete Nancy 2.x recreation. Routing supports
exact, case-sensitive literals and whole-segment `{name}` captures. Literals take
precedence; equal-specificity overlapping patterns fail during registration.
Captures are nonempty, matched on the escaped path, then decoded once. Encoded
slashes stay within one capture, `+` stays `+`, and malformed escapes/invalid
UTF-8 return 400 before hooks. Parameter names use ASCII letters, digits and
underscores, beginning with a letter or underscore; duplicate names are rejected.

There are no redirects or path cleaning. Unicode literals work; noncanonical
percent-encoded spellings do not alias literal routes. This strict policy is
provisional and is not Nancy's full normalization contract or scoring algorithm.
Optional/default, constrained, greedy, regex and composite captures are deferred.
Route registration copies the route table and dispatch scans it; no large-route
performance claim is made.

Automatic HEAD resolves to GET and suppresses the body while preserving its byte
length. `ExplicitHeadRouting(true)` selects only declared HEAD routes. OPTIONS
returns an empty 200 with sorted declared methods, including an empty Allow value
for unknown paths; explicit OPTIONS takes precedence. 405 responses advertise
declared methods without adding an implicit HEAD. These policies follow the Rust
tests and the pinned Nancy resolver. HEAD errors and 204/205/304 have no body.

The Rust greetings scenario now has Go behavior tests, including concurrent state
sharing and a capture round-trip fuzz target. Binding, negotiation, views,
complete pipelines, host adapters, security and full parity remain future milestones. The research issues
remain open; the hello-world choice does not settle every architecture decision.

Core identity, request-owned values/state, response helpers and the public
`nancytest` client are documented in [core](docs/core.md) and
[testing](docs/testing.md). [Milestone01 acceptance](docs/milestone-01.md) maps
the seven scoped issues to executable evidence and remaining boundaries.

Routing supports typed constraints, optional/default/greedy and regex captures,
conditions, policy configuration and immutable typed route metadata. See
[the routing contract](docs/routing.md), [runnable metadata example](examples/routing/main.go)
and [milestone02 acceptance evidence](docs/milestone-02.md).

Advanced application startup, dependency lifetimes, bounded admission and cooperative
deadlines: [lifecycle](docs/lifecycle.md), [pipelines](docs/pipelines.md),
[milestone 03 acceptance](docs/milestone-03.md).
