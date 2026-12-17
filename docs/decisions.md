---
governs:
  paths: []
  shapes: [decisions]
  verify: source
---

# Decisions

## 2026-12-16 — Standard Go foundations and Nancy-shaped modules

- **Context:** The user prioritized Nancy's ergonomic API and asked to compare the
  Tokio/Tower roles against Go before implementing.
- **Decision:** Use the Go runtime and net/http boundary, with ordinary plain-return
  handlers, immutable module registration, module-local Before hooks and explicit
  dependencies captured in closures. Keep Task as the selected local runner.
- **Placement:** Root runtime, `examples/`, `Taskfile.yml`; see comparison/parity docs.
- **Rejected:** Importing a complete existing Go framework as the public/runtime API.
- **Deferred:** Full Nancy parity, complete pipeline semantics, performance claims.

## 2026-12-16 — Optional Go generation

- **Context:** The user requested an optional macro-style API while retaining the builder.
- **Decision:** Parse annotated Go structs/methods and generate ordinary `.Module()`
  registration wrappers over the current runtime. Keep output checked in and add
  a nonmutating stale-output check. Use only standard-library parser/AST tools.
- **Placement:** `cmd/nancygen`, `internal/nancygen`, `examples/generated`.
- **Rejected:** A new runtime dispatcher or standalone custom route language for this slice.
- **Deferred:** Arbitrary types, aliases, typed conversion, build-specific annotations.

## 2026-12-16 — Milestone branches and review evidence

- **Context:** The user asked for one merge/cleanup of the baseline, followed by one
  branch per milestone so each milestone can be closed together.
- **Decision:** Keep future milestone work together, require its acceptance evidence,
  run checks before merging, and clean only branches verified merged. Research
  issues remain open until their broader criteria are fulfilled.
- **Placement:** Workflow in `architecture.md`; GitHub Actions in `.github/workflows/`.
- **Rejected:** Closing research/parity milestones on this prototype alone.
- **Deferred:** Pre-commit behavior and cold-build constraints are not recorded.

## 2026-12-16 — Temporary plans and documentation manifest

- **Context:** The installed vibe-architect workflow requires a governing-doc manifest.
  No prior tracked/ignored superpowers plan convention exists; repository visibility
  is public and the current work is an unreleased prototype.
- **Decision:** Ignore temporary `docs/superpowers/` artifacts; track durable product,
  architecture and decision docs with a generated `docs/MANIFEST.md`.
- **Rejected:** Treating temporary planning artifacts as authoritative architecture.

## 2026-12-16 — Reviewed research foundations and quality gates

- **Decision:** Standard HTTP interoperability and a Nancy-specific matching layer
  are the baseline recommendation after equivalent stdlib/chi/Gin prototypes.
  Public ergonomic modules and plain returns remain central. See
  `research/http` and `docs/research/http-foundations.md` for measured tradeoffs.
- **Rejected:** Adopting chi/Gin defaults as Nancy's resolution semantics, another
  async executor, a standalone DSL, or a new template interpreter.
- **Defaults:** html/template, slog, testing/httptest, Task; optional Jet/templ and
  tracing remain adapters. See supporting-foundations and api-and-sequencing docs.
- **Verification:** Shared serial shell gates serve Task and independent CI.
  Coverage-backed go-crap v0.5.1 preserves threshold30 with pessimistic missing
  coverage; tools remain outside runtime dependencies. The local Go1.26.8 result
  does not replace latest-patch CI on both supported release lines.
- **Deferred:** Every planned/partial Nancy inventory family still requires its
  implementing issue and executable behavioral evidence; structural verification
  does not assert complete runtime parity.

## 2026-12-16 — Core ownership and acceptance

- **Decision:** Keep immutable registration/Clone snapshots, explicit stable module
  IDs, synchronous catalog build and one net/http dispatcher. Factory-created
  request state, Items and materialized response snapshots are request-owned;
  captured dependencies and override objects remain caller-owned.
- **Verification:** Public in-memory nancytest contracts and native HTTP tests
  cover different boundaries. Generated downstream wrappers and plain modules
  compose with the same identity, state, context and response APIs.
- **Scope:** `milestone-01.md` audits seven issue contracts. Inventory subtests
  prove structural specification evidence; planned behavior destinations remain
  separate. Bind is future04; Param[T] is current. General lifecycle/DI disposal
  remains03. Exact URI/link differences are recorded in core.md.

## 2026-12-16 — Milestone02 routing and metadata

- **Decision:** Preserve strict escaped structural routing by default; explicit
  NancyPath, IgnoreCase and AllowOverlaps select compatibility policies. Use Go
  RE2 compiled at registration with documented .NET syntax differences and bounded
  route/path/state work. Typed constraints preserve numeric precision with Decimal,
  GUID and Version adapters; dates use deterministic formats rather than ambient
  culture. Application owners follow root-first declaration order independently
  of route insertion order.
- **Literal policy:** Pinned RouteCache and DefaultRouteSegmentExtractor preserve
  declarations as path data; LiteralNode compares them directly.
  DefaultRouteResolver decodes requests with form-style plus conversion. NancyPath
  therefore keeps declaration `+` literal and requires request `%2B` to match it.
  Pure and composite literals share this policy. Composite fragments select decoded
  or strict representation before regexp quoting; assembled regex is never decoded.
  This corrects the earlier pure-literal plus normalization bug.
- **Ownership:** Immutable method buckets and compiled patterns refer to current
  snapshot route indexes. Exact typed metadata uses a private immutable pointer
  store so Route stays comparable. Named metadata factories compile at registration;
  explicit module IDs replace assembly scanning. Caller objects remain caller-owned.
- **Verification and limits:** docs/milestone-02.md records source, tests and shared
  serial quality gates. Unsupported regex constructs fail startup. Metadata does
  not imply negotiation/return-type parity, and no whole Nancy parity is claimed.


## 2026-12-16: Application-owned admission and cooperative budgets

One Application owns running and parked requests under its existing lifecycle lock.
AdmissionConfig is a typed immutable builtin, with unlimited zero defaults. Capacity
waiters use change events and bounded timers; FIFO is not promised. Shutdown wakes
waiters immediately and keeps resources until running callbacks finish. Request
budgets include queue time and flow through Request.Context. Go callbacks remain
synchronous and cooperative: no detached timeout goroutine can outlive owned scope.
Cancellation only changes default terminal error status when the failure matches
that request cause. Existing custom and intentional responses remain authoritative.
This adapts Nancy async cancellation and Tower readiness to net/http ownership.

## 2026-12-17 — Explicit validation roles and optional maintained tags

- **Decision:** Keep root Validator[T]/ValidatorFunc contracts independent of HTTP and
  libraries, with fresh ordered results, safe field/model metadata and preserved fault
  causes. Exact named immutable registrations compose all validators for T; missing
  validation is a fatal configuration fault. Independent typed fluent/custom rules and
  a context-based localization hook implement both shipped integration roles.
- **Protected routes:** BindValidated opts into JSON 400/413/415/422 responses and
  prevents rejected business effects, using the existing supported handler shape.
  Direct helpers preserve application response authority. Existing cleanup owns uploads.
- **Adapter:** Same-module validationtags pins go-playground/validator/v10 v10.30.6
  for maintained declarative/nested/custom rules. All registration finishes before
  publication. Direct graphs are bounded/cycle-checked, private upload owners skipped,
  and map-key namespaces redacted. Nil model pointers are invalid data. The root runtime
  and generator import closure remains stdlib/root-only; go.mod/go.sum explicitly carry
  optional adapter dependencies, included in all root quality checks.
- **Adaptations:** Go zero/pointer presence, rune lengths, grouped duplicates, fresh
  results and explicit missing diagnostics replace CLR/ToDictionary/module-state behavior.
  No CLR scanning/attribute syntax, exact FluentValidation syntax, general response
  formatter or negotiation compatibility is claimed.
- **Reviewed limitation:** XML currently copies ancestor token/raw storage with
  O(body size times depth) retained amplification under configured hard bounds. Preserve
  the tested custom decoder namespace behavior in this milestone and document the
  limitation explicitly instead of claiming a linear-memory parser rewrite.
- **Evidence:** validation*_test.go, validationtags/validationtags_test.go,
  examples/validation, binding_naming_bounds_test.go and milestone-04.md.
