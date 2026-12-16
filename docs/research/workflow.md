# Local Go workflow

Keep the existing Task entry point for repository checks and use ordinary Go
commands inside the recipes. Task expresses ordering explicitly and gives
contributors named commands for generation, tests and race checks. A direct
shell sequence gives CI and contributors the same Go flags without requiring
a runner. The just and Make recipes are runnable alternatives for this
experiment. [Repository Taskfile](../../Taskfile.yml),
[Task dependency and task-call semantics](https://taskfile.dev/docs/guide/dependencies).

## Serial comparison

All four runners checked the same isolated [HTTP module](../../research/http)
with these commands, in order.

```sh
set -e
formatted=$(gofmt -l .)
test -z "$formatted"
go build -p 1 ./...
go vet -p 1 ./...
go test -count=1 -p 1 -parallel 1 ./...
CGO_ENABLED=1 go test -race -count=1 -p 1 -parallel 1 ./...
```

`-p 1` limits the Go command's package and build-program concurrency.
`-parallel 1` limits tests that call `t.Parallel` within one test binary.
`-count=1` executes the tests even when a cached test result is available.
Separate runner invocations were also serialized. Race checks used cgo and
GCC 15.2.0 on Linux amd64 with Go 1.26.8. The detector reports races in executed
code paths. [Go command documentation](https://pkg.go.dev/cmd/go),
[Go race detector](https://go.dev/doc/articles/race_detector).

| Runner | Execute inside `research/workflow` | Ordering and setup | Warm wall time |
| --- | --- | --- | --- |
| Direct Go 1.26.8 | `./check.sh` | POSIX shell with `set -eu` and sequential Go commands | 3.98 s |
| Task 3.55.0 | `task check` | Ordered `cmds` in YAML. Install the Task CLI separately | 4.11 s |
| just 1.49.0 | `just check` | Recipe lines run in separate shell invocations. The directory change is part of each line | 3.99 s |
| GNU Make 4.4.1 | `make -j1 check` | A phony target runs recipe lines in order. The directory change is part of each line | 4.01 s |

All four passed formatting, build, vet, tests and race checks. A temporary
`go` shim placed first in `PATH` recorded the first argument to each Go
command and returned exit status 42 on `vet`. Each runner recorded only
`build` and `vet` and exited nonzero. A separate `gofmt` shim printed to
stderr and exited 42 with empty stdout. All four runners then exited nonzero
before invoking `go`. The assignment captures the formatter's exit status
before testing its output. The warm times are one pass per runner,
in table order, with the same populated caches and test result caching
disabled, recorded before the formatter error-propagation fix. The first
direct pass, with new race compilation in the cache,
took 35.75 s. These observations measure the suite and tool invocation
together. They provide no reliable estimate of a cold build or runner
overhead. [just manual](https://just.systems/man/en/),
[GNU Make recipe execution](https://www.gnu.org/software/make/manual/html_node/Execution.html),
[GNU Make phony targets](https://www.gnu.org/software/make/manual/html_node/Phony-Targets.html).

## Reproduce

Run from the repository root. The timed run used a pinned Task binary
installed in `/tmp` before the comparison. The commands use Go's normal
cache locations unless the corresponding environment variables are set.

```sh
task_bin=$(mktemp -d)
GOBIN="$task_bin" go install -p 1 github.com/go-task/task/v3/cmd/task@v3.55.0
cd research/workflow
/usr/bin/time -f 'direct elapsed=%e' ./check.sh
/usr/bin/time -f 'Task elapsed=%e' "$task_bin/task" check
/usr/bin/time -f 'just elapsed=%e' just check
/usr/bin/time -f 'Make elapsed=%e' make -j1 check
```

Each runner uses only the isolated module. For a race-only rerun, use the
same flags directly in `research/http`.

```sh
CGO_ENABLED=1 go test -race -count=1 -p 1 -parallel 1 ./...
```
