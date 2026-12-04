# herdrctl

- **Binary:** `herdrctl`
- **Module:** `github.com/specsnl/herdrctl`

Create, delete, start, stop and list herdr machines on UpCloud. Scaffolded from
[`specsnl/specs-go-cli-template`](https://github.com/specsnl/specs-go-cli-template); structure and conventions
mirror [`specsnl/labelsync`](https://github.com/specsnl/labelsync) and
[`specsnl/tofu-age`](https://github.com/specsnl/tofu-age).

## Commands

**Every command runs through [Task](https://taskfile.dev).** Never invoke `docker compose`, `go`, or `npx`
directly — the Taskfile wraps Docker Compose services that pin the Go, golangci-lint, goreleaser and Node
versions, and set the shared build caches. Running the underlying tool directly uses whatever happens to be
installed locally, which is not what CI runs.

The `volume-init` service creates the cache directories in the shared volume and hands them to the host user.
Task runs it before any other service, with `docker compose run --rm` and at most once per invocation, so a run
leaves no stopped containers behind.

Run `task --list` for the full set. The ones used most:

| Command                | What it does                                                                                  |
|------------------------|-----------------------------------------------------------------------------------------------|
| `task checkall`        | Every check CI runs: `tidy:check`, `lint`, `lint:docker`, `test`, `release:check`, `md:check` |
| `task tidy:check`      | `go mod tidy -diff` — fails if `go.mod`/`go.sum` are untidy                                   |
| `task tidy`            | `go mod tidy`                                                                                 |
| `task lint`            | `golangci-lint run`                                                                           |
| `task lint:fix`        | `golangci-lint run --fix`                                                                     |
| `task lint:docker`     | `hadolint Dockerfile`                                                                         |
| `task test`            | `go test -race ./...`                                                                         |
| `task md:check`        | markdownlint over every Markdown file                                                         |
| `task md:fix`          | Align Markdown tables, then apply autofixable rules                                           |
| `task build`           | Build `./herdrctl` for this machine                                                           |
| `task release:check`   | Validate `.goreleaser.yml`                                                                    |
| `task release:dry-run` | Build a snapshot release — the archives and `checksums.txt` — into `dist/`                    |
| `task dc:shell`        | Shell into the `go-builder` service                                                           |

Run `task checkall` before pushing; it mirrors CI. Every step reports; none of them writes. `task build` runs
`task lint` first, but not the tests or the Markdown checks.

## Workflow

- **Always work on a branch off `main`.** Implementing an issue starts with
  `git checkout -b <type>/<short-slug> main` — never commit to `main` directly. Changes reach `main` through a
  pull request, merged with a merge commit.
- **One issue, one branch, one pull request.** Reference the issue in the PR description so it closes on merge.
- **Run `task checkall` before pushing.**
- **Close the loop against the issue.** Before opening the PR, re-read the issue, tick the checkboxes the change
  satisfies, and say plainly in the PR what is left unticked and why.

## Releasing

Push a `v`-prefixed tag (`v1.2.0`, or `v1.2.0-rc.1` for a release candidate). The `Release` workflow then:

- runs goreleaser, which publishes the archives and `checksums.txt` to a GitHub release;
- updates the `herdrctl@rc` cask in `specsnl/homebrew-tap` on every tag, and the `herdrctl` cask on
  finals only;

The rulesets for `main` and for tags are in `.github/rulesets/`; import them under the repository's Settings → Rules →
Rulesets.

## Conventions

- **The product goes to stdout; diagnostics and errors go to stderr.**
- **`main` is the only place that calls `os.Exit`, and the only place that prints an error.** Commands return
  errors. The root sets `SilenceUsage` and `SilenceErrors`, so Cobra prints neither a usage block nor its own
  copy of the error.
- **Sentinel errors are always wrapped with `%w`**, so `errors.Is` keeps matching through every layer that adds
  context.
- **Code changes require tests and docs.** Add or update `*_test.go` files covering the changed behaviour, and
  update [docs/design.md](./docs/design.md) when the change affects a documented design decision. Update the
  README only when what herdrctl *is*, or how it is installed, changes.
- **Tests default to stdlib `testing`.** No test framework dependency. Prefer table-driven tests, and drive
  commands through `cmd.NewRootCmd()` with `SetOut`/`SetErr` pointed at buffers, so a test asserts on exactly
  what reaches each stream.
- **`Version` stays at `internal/cmd.Version`.** The Dockerfile and `.goreleaser.yml` inject it by that path with
  `-ldflags -X`, and a test asserts that they still do.
- **Keep paired versions in step:** the golangci-lint image in `compose.yml` and `version` in `ci.yml`.

## Package layout

```text
herdrctl/
├── main.go          # cmd.Execute(), the single error print, os.Exit
└── internal/
    ├── cmd/         # one file per Cobra command
    ├── herdr/       # names, the config edits, the stack outputs and the tables; runs nothing
    ├── infra/       # the Runner, the OpenTofu checkout's tools and the Ansible checkout
    │   └── infratest/   # the fake Runner
    └── tailscale/   # the Tailscale API client
```

**Never run a real `up`, `delete`, `home rm`, `stop` or `start` without asking first:** they change billed
UpCloud resources. Tests use the fake Runner and `httptest`; `ls` and `home ls` only read.

## Documentation

| File                               | Description                                          |
|------------------------------------|------------------------------------------------------|
| [docs/design.md](./docs/design.md) | The design: goals, decisions, CLI, package structure |
