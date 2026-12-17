---
governs:
  paths: ['*.go', 'go.mod', 'Taskfile.yml', 'cmd/**', 'internal/**', 'examples/**', '.github/**', 'research.tmp/**', 'research/**', 'docs/reference/**', 'scripts/quality/**', 'nancytest/**', 'validationtags/**']
  shapes: [placement, build-constraints]
  verify: source
---

# Architecture and verification

## Placement

| Change | Location | Evidence |
| --- | --- | --- |
| Reusable Nancy runtime and external-package contracts | Root Go package and `*_test.go` | `go.mod`, `nancy.go`, `handler.go`, `routing.go`, `response.go`, `context.go`, `values.go` |
| External module/extension contract fixtures | `internal/corefixture/` | `module_test.go`, `catalog_test.go` |
| Runnable standard middleware composition | `examples/middleware/` | Native HTTP example |
| Public in-memory application test helpers | `nancytest/` | External package contracts; runtime never imports helpers |
| Optional generator CLI | `cmd/nancygen/` | `cmd/nancygen/main.go` |
| Generator parsing/validation/rendering | `internal/nancygen/` | `internal/nancygen/generate.go` |
| Shared behavior assertions for both API examples | `internal/exampletest/` | `internal/exampletest/greetings.go` |
| Runnable examples, including generated source | `examples/hello/`, `examples/composition/`, `examples/generated/` | Their `main.go` and application factories |
| Exploratory standard-library probes, separate module | `research.tmp/` | `research.tmp/go.mod`; not included by root `go test ./...` |
| Local checks and independent CI | `Taskfile.yml`, `.github/workflows/go.yml` | Serial Task recipes and Go-version/race jobs |
| Behavior provenance and scope | `docs/*parity.md`, comparison/generator docs | Source/test mappings in those documents |

The root runtime package and generator import only standard-library/root code.
The optional `validationtags/` package in this same module imports pinned
`go-playground/validator/v10` and its transitive dependencies recorded in go.mod/go.sum.
Importing the root package does not import that adapter; the module dependency graph
still includes it. It is included in the root test, race, coverage and CRAP gates.
The generator imports the runtime, not the reverse (`internal/nancygen/generate.go`).
Application code can use the runtime without depending on the generator.

## Gate commands

`task check` invokes `sh scripts/quality/check.sh`. This shared serial gate runs
formatter regression/check, generator freshness, structural parity verification,
root and all three isolated modules' build/vet/test/race checks, the existing
capture plus binding fields/JSON/XML/multipart/extensions fuzz smokes and coverage-backed CRAP 30. `scripts/quality/crap.sh`
measures every module with `-coverpkg=./...`, scans each module separately with its own import-path mapping, covering all Go
production source using isolated `github.com/padiazg/go-crap@v0.5.1`.
Quality tools remain separate from runtime imports. CGO and a C compiler are required for race tests.
Generate changes deliberately with `task generate` before checking freshness.

| Added area | Placement |
| --- | --- |
| Independent HTTP/template probes | `research/http`, `research/support` (separate modules) |
| Runner comparison recipes | `research/workflow` |
| Pinned Nancy inventory and structural CLI | `docs/reference`, `internal/parity`, `cmd/parity` |
| Shared Task/CI quality gates and regressions | `scripts/quality` |

## Build constraints

- **Pre-commit hook compiles:** not recorded
- **Cold build cost:** not recorded
- **Concurrent builds safe:** not recorded

Until measured otherwise, serialize expensive local build/test phases. The Task
recipe already does so. CI uses isolated runners (`.github/workflows/go.yml`).

## Workflow

User instruction: "one milestone one branch so whole milestone can be closed at
once." The initial API/generator work is merged once as a baseline. Subsequent
milestones use one feature branch and a PR covering that milestone's acceptance
criteria, tests, documentation and explicit deferred work. Do not mark a milestone
complete from a prototype subset. Preserve prior tests while adding meaningful
success, invalid-input, failure, boundary and concurrent cases where applicable.

No force deletion or destructive checkout cleanup. Verify the PR merged, update
the default branch with a fast-forward pull, then delete only its landed branch.
Plans/spec storage has no earlier established repository practice; this is a
public repository (`gh repo view`) and unreleased prototype work. Temporary
superpowers plans remain ignored; durable decisions belong in these docs.

## Traps

| Deliberate behavior | Evidence |
| --- | --- |
| Registration returns snapshots; ignored return values lose the registration. | `doc.go`, `modules_test.go` |
| Module Before hooks do not become parent/global middleware through Include. | `greetings_test.go` |
| Strict path defaults are preserved; explicit NancyPath normalization and length/score/order ranking are implemented. | README, routing tests and comparison |
| Runtime handler signatures are checked at startup. Generated wrappers are ordinary compiler-checked Go, with bounded structural validation first. | `handler.go`, generator docs/tests |
| `Run` is a small convenience server; applications own advanced lifecycle policies. | `nancy.go`, README |

Doc manifests are generated with the globally installed vibe-architect
`bin/build-manifest.py`, as required by its shipping workflow. Unknown product
intent is not inferred from implementation; see `product.md` (`verify: ask`).

Request context/value contracts and deliberate Nancy adaptations are documented in
`core.md`. Request-owned Items and copied final response state are initialized at
dispatch; arbitrary application objects remain caller-owned.

Milestone01 criterion evidence and Go adaptations live in `milestone-01.md`.
Optional generation and public test helpers compose with the root dispatcher;
request-state factories run after selected captures and before module hooks.

Route syntax compilation and bounded matching are in `routing_pattern.go` and
`routing_match.go`; request escaped/decoded segmentation stays in `routing.go`.
The dispatcher consumes a single private routeMatch containing request-owned params,
length and score. See `routing.md` for strict paths and regex adaptations.

Constraint registry compilation and built-ins are separated across
`routing_constraint*.go`; `routeMatch` also carries a request-owned typed value
dictionary. Constraint callbacks run during matching, before winner state/hooks.
See `routing.md` for numeric/culture adaptations and callback ownership.


Task3 routing selection/configuration is in routing_selection.go,
routing_config.go and routing_extensions.go. Immutable method buckets reference
current snapshot route indexes, so hook/state updates never stale handler state.
No global or request-result route cache exists; constraints stay compiled module
locally. Public match/resolve contracts expose owned candidate captures without
handler replacement. See routing.md for policy and ownership contracts.

Milestone02 adds immutable typed route metadata: route options and named factories
associated with explicit module IDs compile into private exact-type stores.
Caches refer to snapshot route indexes; inspection, dispatch and extension candidates
share template metadata without factory execution. Caller metadata objects retain
caller ownership. See docs/milestone-02.md for acceptance and documented adaptations.

Typed immutable component configuration lives in configuration.go and configuration_types.go.
Nancy and dispatch Context expose the same parent application snapshot; only startup
Configure evaluates providers. See configuration.md for ownership and adapter limits.

Application runtime ownership and explicit request cleanup live in application.go and
request_lifecycle.go; routing_selection.go materializes a response before transport.
See lifecycle.md for startup, draining, cleanup and host ownership contracts.

Optional dependency registration and declared graph validation live in
`dependency_registration.go`; `dependency.go` supplies typed lookup and small
cache/scope adapters over application/request cleanup. Runtime never imports a
third-party container or nancytest. Include imports exact local type bindings but
retains the receiving application's host adapter. Build only prewarms dependencies;
it does not repeat configuration, metadata or constraint compilation.

Named application/module pipelines and native module middleware use the single request
execution context and finalizer. See [pipelines.md](pipelines.md) for ordering, bounded
error/status handling, writer capabilities and constructor ownership.

AdmissionConfig uses the same typed configuration snapshot. Application owns bounded
event-driven admission and cooperative deadlines; see [lifecycle.md](lifecycle.md).

Model binding uses private presence nodes in binding_values.go and one policy
application layer in binding_policy.go. Source adapters collect input without
mutating protected targets. BindInto commits the candidate once after checking
errors and cancellation. Bounded JSON/XML/URL-encoded body caching belongs to the existing
requestScope; binding adds no dispatcher or lifecycle owner. JSON/XML adapters preserve leaf presence and share policy application; multipart
uses a single DeferCleanup upload owner for generated paths and opened readers.
Multipart shares the parser selection lock and common binding policy; named
custom binding roles are implemented in binding_extensions*.go. See [uploads.md](uploads.md). See [binding.md](binding.md).


Binding extensions live in binding_extensions*.go and feed the existing presence
and policy layer. Exact typed registrations are immutable Nancy snapshots; callback
source snapshots exclude the protected target and host readers. Custom byte input
uses the same request-scope cache; upload readers retain the existing cleanup owner.
Native pre-parsed multipart storage remains host-owned. See binding.md for source
staging, once-per-attempt conversion, error trees and the trusted callback boundary.


Validation contracts, exact named registrations, independent typed fluent rules and
opt-in BindValidated responses live in validation*.go. Domain validators receive only
context.Context and T. Optional validationtags owns a configured library instance,
bounds direct graphs, redacts map-key namespaces and freezes registration before use.
No handler reflection shape or default response negotiation changed. See
[validation.md](validation.md) and [milestone-04.md](milestone-04.md).
