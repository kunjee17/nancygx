---
governs:
  paths: ['*.go', 'go.mod', 'Taskfile.yml', 'cmd/**', 'internal/**', 'examples/**', '.github/**', 'research.tmp/**']
  shapes: [placement, build-constraints]
  verify: source
---

# Architecture and verification

## Placement

| Change | Location | Evidence |
| --- | --- | --- |
| Reusable Nancy runtime and external-package contracts | Root Go package and `*_test.go` | `go.mod`, `nancy.go`, `handler.go`, `routing.go`, `response.go` |
| Optional generator CLI | `cmd/nancygen/` | `cmd/nancygen/main.go` |
| Generator parsing/validation/rendering | `internal/nancygen/` | `internal/nancygen/generate.go` |
| Shared behavior assertions for both API examples | `internal/exampletest/` | `internal/exampletest/greetings.go` |
| Runnable examples, including generated source | `examples/hello/`, `examples/composition/`, `examples/generated/` | Their `main.go` and application factories |
| Exploratory standard-library probes, separate module | `research.tmp/` | `research.tmp/go.mod`; not included by root `go test ./...` |
| Local checks and independent CI | `Taskfile.yml`, `.github/workflows/go.yml` | Serial Task recipes and Go-version/race jobs |
| Behavior provenance and scope | `docs/*parity.md`, comparison/generator docs | Source/test mappings in those documents |

The root module and optional tool use no external Go dependencies (`go.mod`).
The generator imports the runtime, not the reverse (`internal/nancygen/generate.go`).
Application code can use the runtime without depending on the generator.

## Gate commands

`task check` runs these sequentially (`Taskfile.yml`):

```sh
test -z "$(gofmt -l .)"
go run ./cmd/nancygen -dir examples/generated -check
go build -p 1 ./...
go vet -p 1 ./...
go test -p 1 -parallel 1 ./...
go test -race -p 1 -parallel 1 ./...
```

The race detector needs CGO and a C compiler. Parser changes also run the existing
`FuzzCapturedPathRoundTrip` smoke test (`routing_fuzz_test.go`, CI workflow).
For research changes, run the separate `research.tmp/` module explicitly.
Do not silently regenerate stale source during the check; use `task generate`,
review the output, then recheck (`Taskfile.yml`, generator CLI tests).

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
| Strict encoded-path matching is not yet complete Nancy normalization/scoring. | README, routing tests and comparison |
| Runtime handler signatures are checked at startup. Generated wrappers are ordinary compiler-checked Go, with bounded structural validation first. | `handler.go`, generator docs/tests |
| `Run` is a small convenience server; applications own advanced lifecycle policies. | `nancy.go`, README |

Doc manifests are generated with the globally installed vibe-architect
`bin/build-manifest.py`, as required by its shipping workflow. Unknown product
intent is not inferred from implementation; see `product.md` (`verify: ask`).
