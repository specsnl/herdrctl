# herdrctl design

The plan: goals, decisions, the CLI, and the package structure. Keep it in step as decisions change.

## Goals

Create, delete, start, stop and list herdr machines on UpCloud.

## Decisions

| Decision | Why |
|----------|-----|
|          |     |

## CLI

| Command              | What it does                      |
|----------------------|-----------------------------------|
| `herdrctl version`   | Print the version                 |
| `herdrctl --version` | Same as `version --dont-prettify` |

## Package structure

```text
herdrctl/
├── main.go          # cmd.Execute(), the single error print, os.Exit
└── internal/
    └── cmd/         # one file per Cobra command
```
