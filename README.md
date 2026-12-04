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

herdrctl runs from the root of the OpenTofu checkout that holds the herdr stacks, or with `--dir`. It needs
Docker and the [1Password CLI](https://developer.1password.com/docs/cli/get-started/): tofu, terramate and upctl
run in the checkout's `tofu` compose service, under `op run` with the checkout's env file.

```bash
herdrctl up t1 --owner ilyes --ansible-dir ../ansible   # create herdr-t1 and run the herdr playbook
herdrctl ls                                             # machines of both stacks, with their power state
herdrctl stop t1                                        # or start; a stopped Cloud Native server bills no CPU or memory
herdrctl delete t1                                      # keeps a home volume; --purge-home deletes it too
herdrctl home ls                                        # home volumes, attached and retained
herdrctl home rm t1                                     # delete a retained home volume
herdrctl autostop t1 --idle 2h                          # power off after 2 idle hours; --after 8h, --off, or none to show
```

`HERDR_OWNER`, `HERDRCTL_DIR` and `HERDRCTL_ANSIBLE_DIR` set the defaults of `--owner`, `--dir` and
`--ansible-dir`. Run `herdrctl <command> --help` for every option, and see [docs/design.md](docs/design.md) for
how it works.

## Development

Every command runs through [Task](https://taskfile.dev) and Docker; see [AGENTS.md](AGENTS.md).

```bash
task checkall   # every check CI runs
task build      # ./herdrctl for this machine
```

## License

The MIT License (MIT). Please see [License File](LICENSE) for more information.
