# Nancy greetings: Rust and Go

Both examples implement the local Rust example's contract:

- GET `/greetings/hello/{name}` requires `X-Demo-Key: nancy`.
- Missing/wrong keys return an empty 403 without incrementing visits.
- Allowed greetings return `Hello, {name}! Visit {n}.` followed by a newline.
- GET `/stats/` reads the same counter without the greeting guard.
- GET `/` retains the original hello-world response.

This is a demo guard, not the planned Nancy authentication implementation.

## Go

The actual reusable module in `examples/composition/app.go` is:

```go
func greetings(visits *atomic.Uint64) *nancy.Nancy {
    return nancy.New("/greetings").
        Before(func(c *nancy.Context) *nancy.Response {
            if c.Request.Header.Get("X-Demo-Key") != "nancy" {
                return &nancy.Response{StatusCode: http.StatusForbidden}
            }
            return nil
        }).
        Get("/hello/{name}", func(c *nancy.Context) string {
            return fmt.Sprintf("Hello, %s! Visit %d.\n", c.Params["name"], visits.Add(1))
        })
}
```

The application includes this module alongside an independent stats module.
Tests import the executable's actual factory, rather than copying its setup.

## Rust reference

From local `../nancyrx/examples/support/greetings.rs`:

```rust
pub fn greetings(visits: Arc<AtomicUsize>) -> Nancy {
    Nancy::new("/greetings")
        .before(|ctx| {
            (ctx.header("x-demo-key") != Some("nancy"))
                .then_some(StatusCode::FORBIDDEN)
        })
        .get("/hello/{name}", move |ctx: &Context| {
            let visit = visits.fetch_add(1, Ordering::Relaxed) + 1;
            format!("Hello, {}! Visit {visit}.\n", ctx.params["name"])
        })
}
```

## What this demonstrates

| Concern | Go shape | Remaining tradeoff |
| --- | --- | --- |
| Module boundary | New prefix, Before and Get belong together | Module hooks are not application-global pipelines. |
| Handler result | Ordinary string return | Current method API validates supported signatures at startup. |
| Parameters | `c.Params["name"]`; `c.Param` supports presence checks | Values are strings; typed constraints/binding remain deferred. |
| Guard result | `*Response`, with nil meaning continue | Go uses an explicit response literal where Rust returns an optional status. |
| Shared state | Captured `*atomic.Uint64` | Go ownership needs no Arc clone here; mutable state still requires synchronization. |
| Composition | Include preserves each module's prefix and hooks | Registration is immutable; keep returned snapshots. |
| HTTP boundary | Standard request, headers and http.Handler | Full response streaming/host adapters remain deferred. |

The API is driven by Nancy's cohesive modules, plain results and direct hooks.
No other Go web framework is imported or wrapped. This is not a claim that these
features are unique, or that this implementation is faster than another router.

## Regression evidence

All scenarios in local `../nancyrx/tests/greetings.rs` have corresponding Go
coverage in `greetings_test.go` and `examples/composition/app_test.go`:

- Guard rejection leaves the visit count unchanged; allowed requests share state.
- Parameters decode once, including encoded slash, Unicode, percent and plus.
- Invalid escapes/UTF-8 reject before hooks and handlers, in memory and over HTTP.
- Literal routes win and captures are isolated across sequential/concurrent calls.
- Before hooks run in order, short-circuit, and apply before/after route declaration.
- Root/module hooks stay scoped across inclusion, nested modules and snapshots.
- Routing errors do not run hooks; captures/metadata reach custom guard responses.
- Ambiguous/malformed captures fail at registration.

Additional regression checks cover hook panic handling, capture-aware Allow/HEAD,
literal URL punctuation, and a `FuzzCapturedPathRoundTrip` target.

Deliberate scope: the existing strict path policy and basic literal-count
specificity are retained. Equal-specificity overlapping routes fail at startup;
this is not yet Nancy's full score/condition/tie-resolution behavior. Matching
escaped segments before decoding is the same explicit host-boundary adaptation
used by the Rust example, not a claim of exact Nancy's decode-before-trie policy.

Run:

```sh
task check
go test -run '^$' -fuzz '^FuzzCapturedPathRoundTrip$' -fuzztime 3s -parallel 1 .
go run ./examples/composition
curl -H 'X-Demo-Key: nancy' http://127.0.0.1:3000/greetings/hello/Nancy
curl http://127.0.0.1:3000/stats/
```

After/OnError, typed capture conversion, binding, negotiation, view engines and
full Nancy parity are still open. Preserve these scenarios as those pieces land.

Verification on 2026-12-16 with Go 1.26.8 and Task 3.55.0: formatting, serial
build/vet/tests and the race detector passed. A short fuzz run passed 3,648
generated cases. The built composition executable also passed loopback checks
for missing/wrong/valid keys, an unchanged counter after rejection, two shared
modules, an encoded slash capture and the original hello-world route.
