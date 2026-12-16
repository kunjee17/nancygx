# In-memory application testing

Import `github.com/kunjee17/nancygx/nancytest` and pass any `http.Handler` to
`New`. `ExampleClient` in `nancytest/client_test.go` is an executable downstream
example using only public APIs. Request builders are immutable snapshots; each
`Do` creates fresh headers, body and state override maps. Context values and
cancellation survive. Objects stored as overrides and handler closures retain
caller ownership. Explicit nil state skips the selected module factory.

`Header` appends values. `Header("Host", value)` sets `Request.Host`; conflicting
Host values fail before dispatch. Cookie convenience validates and copies the
cookie and appends a Cookie header without dropping existing repeated headers.
Query additions preserve the original raw query and append encoded pairs in call
order. `Secure` sets the scheme and TLS metadata. Raw request targets remain
available in RequestURI. `Client.Do(*http.Request)` is the escape hatch for a
single dispatch: the caller owns its request and body, including malformed input.

`New` panics for nil or typed nil handlers. Invalid builder requests return
`ErrInvalidRequest`. Handler panics propagate. Assertions run after dispatch,
call `Helper`, and report mismatches through `Errorf`. Result.Body is an owned
snapshot independent of the recorder. Recorder/Response expose handler-level
results; native wire parsing, framing and protocol validation remain real server
tests. This package neither creates a listener nor supplies another dispatcher.

Run `go test ./nancytest -run ExampleClient` and
`go test . -run TestCoreHTTPGolden` for the example and checked-in JSON contracts.
The golden fixtures assert exact headers, bytes and status for Unicode captures,
malformed paths, missing routes, method rejection, HEAD, Before rejection and safe
panic/error responses. Runtime packages never import nancytest.
