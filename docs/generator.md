# Optional comment-driven module generator

The ordinary builder remains the primary runtime API. The optional `nancygen`
command reads Go line comments and emits ordinary registrations. It uses only
the standard library and the existing runtime; it adds no request-time dispatcher
or reflection. These comments are a Nancygx tooling convention, not Go macros.

The runnable example is `examples/generated/greetings.go`:

```go
//nancy:module /greetings
type Greetings struct {
    Visits *atomic.Uint64
}

//nancy:get /hello/{name}
func (g *Greetings) Hello(name string) string {
    return fmt.Sprintf("Hello, %s! Visit %d.\n", name, g.Visits.Add(1))
}
```

The generated `(*Greetings).Module()` returns a `*nancy.Nancy`, usable alongside
hand-written modules through `Include`. It captures the original receiver; it
does not copy dependencies or call route methods at registration. Keep shared
mutable fields concurrency-safe, just as with ordinary handler closures.

## Commands

From the repository root:

```sh
go generate ./examples/generated
go run ./cmd/nancygen -dir examples/generated -check
go run ./examples/generated
```

`task generate`, `task generate-check` and `task generated` expose the same steps.
The source file's directive is:

```go
//go:generate go run ../../cmd/nancygen -output zz_nancy.gen.go
```

For a consuming project, `go run github.com/kunjee17/nancygx/cmd/nancygen@<version>`
can be used with a published version or commit. No release version is declared
yet. Generation is explicit; `go build` does not run it. Commit generated output
so consumers can build without installing or running the generator. The check
mode fails on missing/stale output and never regenerates it silently.

## Supported declarations

- Attach `//nancy:module /prefix` to a nongeneric struct. An individual type inside
  a grouped declaration can carry its own comment.
- Attach `//nancy:get /path`, `post`, `put`, `patch`, `delete`, `head`, `options`,
  `connect` or `trace` to a method of that struct. Use lowercase directive names.
- A named `string` parameter binds the capture with the same name. Parameters may
  be grouped (`first, last string`) and ordered independently of their path order.
  Unused captures are allowed. An optional `*nancy.Context` argument can appear in
  any position; normal import aliases for the runtime are recognized.
- Route results are `string`, `[]byte` or `nancy.Response`. String and Response
  handlers may also return `error`, matching the current builder contract.
- Attach `//nancy:before` to a method taking `*nancy.Context` and returning
  `*nancy.Response`. Nil continues; a response short-circuits.
- Pointer and value receivers are accepted; the generated Module method uses a
  pointer receiver. A nil module pointer fails at module construction.

Files are scanned in lexical filename order, declarations in source order.
Before hooks run in that order; all are registered before the module's routes.
Only the current literal/named-capture syntax is supported. Validation delegates
to the existing runtime, including duplicate/ambiguous route rejection.

## Diagnostics and boundaries

Unknown/misplaced directives, malformed paths, missing capture bindings,
unsupported signatures and collisions with the generated `Module` method produce
file/line/column diagnostics. Generation validates declaration structure; ordinary
Go compilation still checks method bodies and type correctness. It does not
execute user code or infer arbitrary parameter types.

The prototype deliberately excludes generics, type aliases in handler signatures,
dot-imported runtime types, arbitrary model returns, integer capture conversion,
embedded-module discovery and build-tagged/platform-specific annotated files.
Predeclared `string`, `byte`, `error`, `nil` and `panic` identifiers must not be
shadowed at package level. The `Module` name is reserved for the generated method.

Tests and generated source are excluded from scanning. Output is deterministic,
gofmt-formatted, and replaced atomically only after successful validation. The
command refuses to overwrite a file without its own generated ownership marker.
One ordinary output filename is accepted within the selected package directory.

## Verification

The hand-written composition and generated example run the same shared contract
in `internal/exampletest/greetings.go`: rejected guards, unchanged rejected-state
counts, independent modules, Unicode/escaped captures, concurrent access and native
HTTP. The generated example is checked in and compiles during every normal build.

`internal/nancygen` tests also generate a separate Go module, compile its wrappers
and exercise grouped captures, context arguments, string/error, Response/error,
binary results and request guards. CLI tests check nonmutating stale-output
detection, preservation after failed generation and protection of user-owned files.
CI runs verification on Go 1.26/1.27, plus independent race/coverage and fuzz checks.

The downstream alias fixture also mixes a generated module with an ordinary
module, assigning identity and request state after Module(), and verifies
overrides, Param[int], Items, ToResponse, ExpandPath and LinkHeader. Generated
methods can call these current public helpers without new directive syntax.
