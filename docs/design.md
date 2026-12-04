# herdrctl design

The plan: goals, decisions, the CLI, and the package structure. Keep it in step as decisions change.

## Goals

Create, delete, start, stop and list herdr machines on UpCloud: the remote dev VMs that run Herdr and coding agents,
reached over Tailscale. herdrctl replaces a POSIX shell script and the Taskfile around it, keeping their behaviour,
and makes every step testable against fakes.

The machines live in two OpenTofu stacks of the OpenTofu checkout:

- `infra/stacks/herdr/persistent`, whose machines are in a file in git;
- `infra/stacks/herdr/ephemeral`, whose machines herdrctl creates and deletes.

## Tools and credentials

herdrctl runs on the host, from the root of the OpenTofu checkout (`--dir`, or `HERDRCTL_DIR`), because it also
needs what only the host has: Docker, the 1Password CLI, the Ansible checkout and the user's terminal.

- **tofu, terramate and upctl** run in the checkout's `tofu` compose service, in the image the checkout pins:
  `op run --no-masking --env-file=op.env -- docker compose run --rm --quiet tofu …`. That is how the checkout's
  own tasks run them, so herdrctl and the tasks always use the same versions, and herdrctl bundles or pins none of
  them.
- **Secrets** come from 1Password through `op run` and the checkout's env files. herdrctl holds no secret
  references. The secrets of `op.env` reach only the container; herdrctl never sees them. `OP_ACCOUNT` selects
  the 1Password account when the CLI is signed in to several.
- **The Tailscale API key** comes from `TAILSCALE_API_KEY` when it is set. Otherwise herdrctl reads it with
  `op run --env-file=op.tailscale.env -- printenv TAILSCALE_API_KEY` on the host, only when `delete` needs it.
  That file is separate from `op.env`, so the other commands don't need the item.
- **Everything one command reads** comes from a single container: a short `sh` script prints `upctl server list`
  and the `tofu output -json` of each stack as one JSON document. One `op run` and one container per read
  instead of one per stack.
- **`autostop`** needs neither checkout: it runs `herdr-autostop` on the machine over `ssh code@herdr-<name>`, which
  resolves over the tailnet with MagicDNS.
- **The playbook** runs through the Ansible checkout's own Task (`task -d <ansible-dir> playbook:herdr`), and
  `ssh-keygen` on the host edits its `known_hosts`.

## The state is the source of truth

The ephemeral stack's machines and retained homes are variables, set from the git-ignored
`ephemeral.auto.tfvars.json`. Every change starts from the stack's `config` output, edits it, writes the file and
applies through terramate. So every laptop sees the same machines, whatever file it has. The variables have no
default, so a run without the file fails instead of planning to delete every machine.

The edits keep each entry as raw JSON. An attribute herdrctl doesn't know survives a change to another machine
unchanged, instead of falling back to the stack's default.

## Decisions

| Decision                                                                                         | Why                                                                                                                                                                    |
|--------------------------------------------------------------------------------------------------|------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Run on the host, and run tofu, terramate and upctl in the checkout's container                   | The checkout pins those tools; herdrctl would otherwise pin a second copy that can drift. Docker, 1Password, SSH and the Ansible checkout are on the host              |
| Homebrew cask, no image                                                                          | It runs on the laptops. In an image it would need Docker, 1Password and SSH from the host                                                                              |
| One container per read                                                                           | Every `op run` and container start costs seconds; `ls` reads two stacks and the server list                                                                            |
| Config entries stay raw JSON                                                                     | A change to one machine must not reset an attribute of another that herdrctl doesn't know                                                                              |
| Refuse a name that a server outside the ephemeral stack has                                      | Hostnames are also names in the tailnet and the inventory                                                                                                              |
| `stop` and `start` by the server UUID from the stack outputs                                     | A server outside the herdr stacks can share the hostname                                                                                                               |
| `delete` removes the tailnet node and the host key, and only warns when it can't                 | The machines join with non-ephemeral keys, so a machine autostop powered off stays in the tailnet; UpCloud reuses addresses. The machine itself is gone by then anyway |
| Only nodes with `tag:herdr` are removed                                                          | A person's own device that shares the hostname is never touched                                                                                                        |
| `--yes` skips herdrctl's confirmation and the apply's                                            | One flag for an unattended run. Without it, `--purge-home` and `home rm` ask first                                                                                     |
| The confirmation reads stdin one byte at a time                                                  | The apply reads stdin next; a buffered reader would swallow what was meant for it                                                                                      |
| No default for `--ansible-dir`                                                                   | The checkouts can be anywhere; `up` fails before it changes anything unless it has one or `--no-playbook`                                                              |
| `autostop` decodes `herdr-autostop status --json` with its `status` package, at a pinned version | One contract, imported instead of copied. A status of another contract version fails instead of being misread                                                          |
| `autostop --json` prints the status bytes as they came                                           | Whoever reads it gets herdr-autostop's contract, not a herdrctl copy of it                                                                                             |
| `autostop` checks the hours (1 to 168) before SSH, and changes the mode with `sudo -n`           | A typo fails without a round trip; `sudo -n` fails instead of hanging on a password prompt                                                                             |

## CLI

| Command                  | What it does                                                                                                    |
|--------------------------|-----------------------------------------------------------------------------------------------------------------|
| `herdrctl up NAME`       | Create an ephemeral machine and run the herdr playbook for it; a machine that exists is applied again unchanged |
| `herdrctl delete NAME`   | Delete an ephemeral machine, keeping its home; then remove its tailnet node and its host key                    |
| `herdrctl home ls`       | List the home volumes of both stacks, attached and retained                                                     |
| `herdrctl home rm NAME`  | Delete the retained home volume of a deleted ephemeral machine                                                  |
| `herdrctl ls`            | List the machines of both stacks, with their power state and plan                                               |
| `herdrctl stop NAME`     | Stop a machine of either stack                                                                                  |
| `herdrctl autostop NAME` | Show the machine's autostop, or set it with `--idle 2h`, `--after 8h` or `--off`, over SSH                      |
| `herdrctl start NAME`    | Start a machine of either stack                                                                                 |
| `herdrctl version`       | Print the version                                                                                               |
| `herdrctl --version`     | Same as `version --dont-prettify`                                                                               |

A NAME is `t1` or `herdr-t1`; both mean the machine `herdr-t1`.

| Flag                         | Commands                  | Default                                         |
|------------------------------|---------------------------|-------------------------------------------------|
| `--dir`                      | all                       | `HERDRCTL_DIR`, else `.`                        |
| `--op-env-file`              | all                       | `op.env`                                        |
| `--owner`                    | `up`                      | `HERDR_OWNER`; required for a new machine       |
| `--keep-home`                | `up`                      | off: no home volume, a 40 GB OS disk            |
| `--vpn`                      | `up`                      | the stack's: `tailscale`                        |
| `--plan`                     | `up`                      | the stack's: `CLOUDNATIVE-4xCPU-8GB`            |
| `--disk`                     | `up`                      | the stack's: 40 GB, or 10 GB with a home volume |
| `--home-size`                | `up`                      | the stack's: 30 GB                              |
| `--ansible-dir`              | `up`, `delete`            | `HERDRCTL_ANSIBLE_DIR`                          |
| `--no-playbook`              | `up`                      | off                                             |
| `--purge-home`               | `delete`                  | off                                             |
| `--tailscale-env-file`       | `delete`                  | `op.tailscale.env`                              |
| `--yes`, `-y`                | `up`, `delete`, `home rm` | off                                             |
| `--idle`, `--after`, `--off` | `autostop`                | none: only show the status                      |
| `--json`                     | `autostop`                | off: a short summary                            |
| `--ssh-host`                 | `autostop`                | `herdr-<NAME>`                                  |

## Package structure

```text
herdrctl/
├── main.go          # cmd.Execute(), the single error print, os.Exit
└── internal/
    ├── cmd/         # one file per Cobra command; the tests drive them against fakes
    ├── herdr/       # names, the config edits, the stack outputs and the tables; runs nothing
    ├── infra/       # the Runner, the OpenTofu checkout's tools and the Ansible checkout
    │   └── infratest/   # the fake Runner
    └── tailscale/   # the Tailscale API client
```

Everything outside the process goes through `infra.Runner`, an HTTP client or a `getenv` function, which the
tests replace: no test reaches 1Password, Docker, UpCloud, Tailscale or a checkout.
