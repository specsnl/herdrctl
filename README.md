# herdrctl

Create, delete, start, stop and list herdr machines on UpCloud.

## Install

Download the archive for your platform from the [latest release](https://github.com/specsnl/herdrctl/releases/latest).
Each release has `herdrctl_<os>_<arch>.tar.gz` for linux and darwin on amd64
and arm64, and a `checksums.txt`.

Or with Homebrew:

```bash
brew install specsnl/tap/herdrctl
```

`specsnl/tap/herdrctl@rc` tracks the newest tag, release candidates included.

## Usage

```bash
herdrctl version
```

## Development

Every command runs through [Task](https://taskfile.dev) and Docker; see [AGENTS.md](AGENTS.md).

```bash
task checkall   # every check CI runs
task build      # ./herdrctl for this machine
```

## License

The MIT License (MIT). Please see [License File](LICENSE) for more information.
