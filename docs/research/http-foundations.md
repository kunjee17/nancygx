# HTTP foundations

Use Go 1.26 `net/http` for the host boundary and a Nancy-specific matcher
for Nancy dispatch semantics. `ServeMux` covers the shared examples and can
mount a Nancy handler beside other host routes with no external dependency.
Constrained fallback, optional defaults and middle greedy captures still
require matcher policy. Keep chi as a reference for scoped middleware and
regexp-constrained candidates. Gin's groups also worked, with a larger linked
dependency set, a framework-specific handler context and an explicit 405
setting. Every adapter used the same bounded decoder and error contract.
[Go routing enhancements](https://go.dev/blog/routing-enhancements).

## Versions

The examples run in the isolated [research/http](../../research/http) module.
The build used installed Go 1.26.8. The Go 1.26 and 1.27 lines were supported
when checked on December 16, 2026. Their current patches were 1.26.12 and
1.27.5. Use a current patch of a supported line for new builds. chi v5.5.0 and
Gin v1.12.0 were the latest releases on their primary release pages. The
probe pins both module versions and records transitive checksums.
[Go release history](https://go.dev/doc/devel/release),
[chi v5.5.0](https://github.com/go-chi/chi/releases/tag/v5.5.0),
[Gin v1.12.0](https://github.com/gin-gonic/gin/releases/tag/v1.12.0),
[module versions](../../research/http/go.mod).

## Behavior

The tests use `httptest.NewRecorder` and call `ServeHTTP` directly. The
composition includes a greetings module that owns a prefix, lookup and
guard, and a separate health module. The pipeline header makes middleware
order observable. The demo access header controls the guard in this probe.

| Shared contract | Go ServeMux | chi | Gin |
| --- | --- | --- | --- |
| `GET /hello` returns plain text, `HEAD` returns the same status and media type with an empty body | GET pattern matches HEAD | Explicit HEAD | Explicit HEAD |
| `OPTIONS /hello` returns 204 and `Allow: GET, HEAD, OPTIONS` | Explicit OPTIONS | Explicit OPTIONS | Explicit OPTIONS |
| Unknown hello path returns 404, POST to hello returns 405 | Native | Native | `HandleMethodNotAllowed = true` |
| Greetings run request middleware, then guard, then handler. Health runs request middleware and its handler | Outer handler and per-route wrappers | Router `Use` and a scoped `Group` | Outer handler and group middleware with `Next` or `Abort` |
| Greeting literal `featured` beats the named parameter route | Specific pattern | Static route | Static route |
| A denied greeting returns 403 before binding or lookup | Shared guard | Shared guard | Shared guard |
| JSON is bounded to 1,024 bytes and requires a known field and a nonblank name | Shared `MaxBytesReader` and strict single-value decoder | Same | Same through `WrapF` |
| Wrong type yields 415, malformed or invalid input 400, valid JSON exceeding the bound 413, lookup failure 500 with a generic JSON error | Shared handler | Same | Same |
| In-flight cancellation reaches lookup and the recorder sees 503 | `r.Context()` | `r.Context()` | `c.Request.Context()` |

The shared contract checks status for router-generated 404 and 405 responses.
The routers supply their own headers and bodies for those responses. The
in-memory cancellation assertion observes the result written by the handler
after lookup stops. A canceled peer may already have closed the connection.
See [shared tests](../../research/http/contract_test.go) and
[application handlers](../../research/http/app/app.go).

The following probes use a fresh router with GET-only registrations, without
the demo's explicit method handling. Precedence probes register the wildcard
first. `/fixed/end` also matches both of the listed overlapping patterns.
[Native routing tests](../../research/http/defaults_test.go).

| Native behavior | Go ServeMux | chi | Gin `New` |
| --- | --- | --- | --- |
| HEAD on a GET-only path | 200 via GET handler | 405, `Allow: GET` | 404 |
| OPTIONS on a GET-only path | 405, `Allow: GET, HEAD` | 405, `Allow: GET` | 404 |
| Same-path literal vs named segment | Literal | Literal | Literal |
| `/{name}/end` vs `/fixed/{name}` | Panics at registration because neither pattern is more specific | `/fixed/{name}` handles the overlap | `/fixed/:name` handles the overlap |

With a real HTTP server, the transport suppresses the HEAD response body.
The demo suppresses it in its handlers too so the in-memory contract can
assert it. The OPTIONS probe targets a path. Server-level `OPTIONS *` is
outside this probe. chi also offers the optional `GetHead` middleware.
The chi Context7 entry served current docs, and Gin's entry served v1.12.0.
The pinned code and probes determined the recorded defaults.
[ServeMux reference](https://pkg.go.dev/net/http#ServeMux),
[chi middleware](https://github.com/go-chi/chi/blob/v5.5.0/middleware/get_head.go),
[chi matcher](https://github.com/go-chi/chi/blob/v5.5.0/tree.go),
[Gin engine](https://github.com/gin-gonic/gin/blob/v1.12.0/gin.go),
[Gin matcher](https://github.com/gin-gonic/gin/blob/v1.12.0/tree.go).

### Constrained, optional and greedy captures

The comparison probes route selection before writing a response. The
numeric constraint is a digits-only regexp, while Nancy's `:int` parses a
bounded typed integer. Nancy v2.0.0 traverses matching children, then ranks
the eligible results by route length and score and checks route conditions.
An unsuccessful constraint rejects its candidate, leaving a matching sibling
eligible. Its tests exercise omitted optional captures and defaults, and
greedy capture at the end or before later segments.
[Nancy constraint](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/Routing/Constraints/IntRouteSegmentConstraint.cs#L24-L33),
[trie traversal](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/Routing/Trie/Nodes/TrieNode.cs#L124-L147),
[resolver](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/Routing/DefaultRouteResolver.cs#L49-L82),
[match ranking](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/Routing/Trie/MatchResult.cs#L66-L88),
[optional and greedy route tests](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/test/Nancy.Tests/Unit/Routing/DefaultRouteResolverFixture.cs#L97-L241).

| Probe | Go ServeMux | chi | Gin |
| --- | --- | --- | --- |
| Register a digit-constrained route alongside a generic capture, request `/items/42` then `/items/ada` | Constraint syntax panics on registration. The generic route receives both requests | `{value:[0-9]+}` beats `{value}` for `42`. `ada` fails the constraint and falls through to the generic route | Competing named routes for the same shape panic. The generic route receives both requests |
| Request `/notes/ada` and omit the segment with `/notes` | Present value works, omission gives 404 with only a named capture | Same | Same |
| Register `/notes` explicitly for omission | Explicit route supplies the demo default | Same | Same |
| Capture `/assets/one/two/three` and try a catch-all before a suffix | Terminal `{value...}` captures `one/two/three`. Nonterminal catch-all registration panics | Terminal `*` captures `one/two/three`. Nonterminal catch-all registration panics | Terminal `*value` captures `/one/two/three`. Nonterminal catch-all registration panics |

An adapter using ServeMux or Gin would need to evaluate competing candidates
before invoking the handler to reproduce Nancy's failed-constraint fallback.
chi supplies the simple regexp-versus-generic case. Typed values, all
constraint rules, optional defaults and their precedence still need Nancy
logic. Registering both concrete alternatives covers a simple optional
segment. Middle greedy matching needs a matcher that can find the suffix
while capturing the preceding segments. These probes cover candidate
behavior. The Nancy behavior above comes from pinned source and tests.
[Capture probes](../../research/http/captures_test.go),
[ServeMux patterns](https://pkg.go.dev/net/http#ServeMux),
[chi route parsing and lookup](https://github.com/go-chi/chi/blob/v5.5.0/tree.go),
[Gin route parsing and lookup](https://github.com/gin-gonic/gin/blob/v1.12.0/tree.go).

### Host delegation and writer capabilities

Nancy v2.0.0's OWIN middleware evaluates `PerformPassThrough` before copying
Nancy's response into the host environment. The predicate defaults to false.
The status-code helper sees the same 404 for a route miss and an intentional
application response. A host that needs to delegate only misses needs an
explicit routing outcome. The OWIN adapter exposes the request environment
through `GetOwinEnvironment`, including optional host-supplied capabilities
such as `websocket.Accept` where available. The self-host and ASP.NET
handlers call the engine and translate its result to the host response.
[OWIN response and delegation](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/Owin/NancyMiddleware.cs#L118-L165),
[default predicate](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/Owin/NancyOptions.cs#L23-L31),
[status helper](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/Owin/NancyOptionsExtensions.cs#L13-L19),
[environment accessor](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy/Owin/NancyContextExtensions.cs#L15-L24),
[OWIN WebSocket extension](https://owin.org/spec/extensions/owin-WebSocket-Extension-v0.4.0.htm),
[self-host](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy.Hosting.Self/NancyHost.cs#L417-L440),
[ASP.NET host](https://github.com/NancyFx/Nancy/blob/dbdbe9428caea06c17d34a507c9216fe35abadc4/src/Nancy.Hosting.Aspnet/NancyHandler.cs#L33-L54).

| Candidate | Delegation before committing a response | Host writer extensions |
| --- | --- | --- |
| Go ServeMux | An outer mux mounts an owned prefix and a downstream fallback. The inner mux owns misses inside its prefix. For route-level delegation, `ServeMux.Handler` alone gives an empty pattern on both a path miss and a method mismatch, so use an explicit match outcome where those differ | Receives the original `http.ResponseWriter`. `http.ResponseController` can reach optional capabilities through wrappers that implement `Unwrap` |
| chi | `NotFound(next.ServeHTTP)` delegates a route miss before writing. The separate method-not-allowed path keeps native 405 | Router passes the writer to its handlers. Middleware that wraps it must preserve optional capabilities or expose an unwrap path |
| Gin | `NoRoute` runs before the default 404 is committed. Reset the pending status to 200 before invoking an ordinary downstream handler that may write a body with implicit status. Enable `HandleMethodNotAllowed` to preserve a distinct 405 | Gin's writer has `Unwrap`, `Flush`, `Hijack` and `Pusher()`. Its `Hijack` assumes the underlying writer implements `http.Hijacker` and rejects calls after body data has been written |

The probes assert downstream receives an outside request exactly once and
can write an implicit 200. A deliberate application 404 and a wrong-method
405 stay with the router. In all three, a synthetic host writer sees
`Hijack` and `SetWriteDeadline` through `http.ResponseController`. This
tests capability forwarding, with the synthetic writer returning sentinel
errors. An HTTP/1.x upgrade handler needs host support for taking over the
connection and must perform the protocol handshake. The standard HTTP/2
writer does not support `Hijacker`, and a Gin writer's outer interface
alone cannot prove support. Live TCP takeover, 101 handshakes, WebSocket
frames, HTTP/2 upgrades and negative capability cases remain unmeasured.
[Host probes](../../research/http/host_test.go),
[ServeMux.Handler](https://pkg.go.dev/net/http#ServeMux.Handler),
[ResponseController](https://pkg.go.dev/net/http#ResponseController),
[Hijacker](https://pkg.go.dev/net/http#Hijacker),
[chi routing and fallback](https://github.com/go-chi/chi/blob/v5.5.0/mux.go),
[Gin fallback](https://github.com/gin-gonic/gin/blob/v1.12.0/gin.go),
[Gin response writer](https://github.com/gin-gonic/gin/blob/v1.12.0/response_writer.go).

## Measurements

The run used Go 1.26.8, Linux amd64 (`GOAMD64=v1`), an Intel Core i7-12700K
and `CGO_ENABLED=1`. The benchmarks used one Go scheduler thread, five samples
and 200 ms per sample. Cells show median ns/op, B/op and allocs/op in that
order.

| Workload | Go ServeMux | chi v5.5.0 | Gin v1.12.0 |
| --- | ---: | ---: | ---: |
| Construct hello router | 1,721 / 2,128 / 26 | 403 / 896 / 12 | 731 / 1,304 / 27 |
| Construct composition router | 4,892 / 3,800 / 57 | 2,231 / 3,792 / 70 | 2,272 / 2,968 / 80 |
| Request hello | 1,714 / 6,160 / 20 | 1,884 / 6,528 / 22 | 1,692 / 6,160 / 20 |
| Request named greeting | 2,640 / 7,096 / 34 | 3,005 / 7,785 / 37 | 2,628 / 7,081 / 33 |
| Request JSON greeting | 3,388 / 8,152 / 45 | 3,604 / 8,521 / 47 | 3,438 / 8,153 / 45 |

Construction measures registration and wrapper setup within an already
running process. The request cases include constructing the test request
and recorder, and the greeting cases include the shared response encoding.
There is no process startup, socket I/O, network latency, concurrent traffic
or production workload in these measurements. A small difference in these
samples does not establish a performance advantage for an application.
[Benchmark code](../../research/http/benchmark_test.go).

The six executables were built separately with `-trimpath` and symbols
included. The external module column counts each executable's `dep` entries
from `go version -m`. The selected module graph includes both comparison
libraries and their metadata and test dependencies. It is distinct from
the per-binary counts.

| Candidate | Hello bytes | Composition bytes | External modules in each binary |
| --- | ---: | ---: | ---: |
| Go ServeMux | 8,475,382 | 8,924,104 | 0 |
| chi | 8,821,525 | 9,278,184 | 1, chi |
| Gin | 20,681,540 | 20,699,384 | 19, including Gin and 18 indirect dependencies |

The selected module graph had 213 edges. chi v5.5.0 declares only its Go
minimum (1.24). Gin v1.12.0 requires quic-go v0.59.0, which brings qpack
v0.6.0, and validator/v10 v10.30.1, which brings locales v0.14.1 and
universal-translator v0.18.1. The Go linker omits some of Gin's declared
modules in this build, including Sonic v1.15.0.
[chi module](https://github.com/go-chi/chi/blob/v5.5.0/go.mod),
[Gin module](https://github.com/gin-gonic/gin/blob/v1.12.0/go.mod),
[probe module graph inputs](../../research/http/go.mod).

The binary sizes depend on the platform, compiler, flags and linked
packages. The root runtime continues to use its existing builder and custom
router. This comparison informs future HTTP foundation work independently
of the public Nancy API.

### Reproduce

From the repository root, run the following sequence. The `go mod graph` and
`go version -m` output provide the exact dependency versions and edges for
the selected module graph and linked executables respectively.

```sh
cd research/http
export CGO_ENABLED=1
go version
go env GOOS GOARCH GOAMD64 CGO_ENABLED
go test -p 1 -parallel 1 -count=1 ./...
go test -p 1 -run '^$' -bench '^Benchmark(Construction|Request)$' \
  -benchmem -benchtime=200ms -count=5 -cpu=1 .
out=$(mktemp -d)
go build -p 1 -trimpath -o "$out/" ./cmd/...
stat -c '%n %s' "$out"/*
go mod graph
for binary in "$out"/*; do
  go version -m "$binary"
done
```

To exercise a built executable, run `"$out/stdlib-hello"` and request
`http://127.0.0.1:8080/hello`. For a composition executable, pass
`X-Demo-Access: allow` on a request to `/greetings/Ada`; `/health` needs no
demo header. Each executable accepts `-addr` to choose its listen address.
