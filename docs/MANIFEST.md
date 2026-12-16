# Docs manifest

Generated from each doc's `governs:` frontmatter. Do not hand-edit the block below — edit the doc and regenerate.

<!-- BEGIN GENERATED - bin/build-manifest.py - do not edit -->

| Doc | Governs paths | Shapes | Verify | Status |
|---|---|---|---|---|
| `architecture.md` | `*.go`, `go.mod`, `Taskfile.yml`, `cmd/**`, `internal/**`, `examples/**`, `.github/**`, `research.tmp/**`, `research/**`, `docs/reference/**`, `scripts/quality/**`, `nancytest/**` | `placement`, `build-constraints` | source | — |
| `configuration.md` | `configuration*.go` | `public-api`, `startup-validation`, `ownership` | source | — |
| `core.md` | `context.go`, `values.go`, `handler.go`, `nancy.go`, `response.go`, `url.go`, `link.go`, `module.go`, `catalog.go` | `public-api`, `request-state` | source | — |
| `decisions.md` | — | `decisions` | source | — |
| `lifecycle.md` | `application.go`, `request_lifecycle.go`, `application_test.go`, `admission.go`, `admission_test.go` | `public-api`, `resource-ownership` | source | — |
| `pipelines.md` | `pipeline.go`, `pipeline_execution.go`, `execution_error.go`, `module_middleware.go`, `pipeline*_test.go`, `testdata/pipeline-release/**` | `public-api`, `lifecycle-order`, `error-contract` | source | — |
| `product.md` | — | `product` | ask | — |
| `routing.md` | `routing*.go`, `testdata/routing-syntax.json` | `route-grammar`, `path-security`, `matching` | source | — |

<!-- END GENERATED -->
