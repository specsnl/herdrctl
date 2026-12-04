package infra

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/specsnl/herdrctl/internal/herdr"
)

// The herdr stacks, relative to the root of the OpenTofu checkout.
const (
	PersistentStack = "infra/stacks/herdr/persistent"
	EphemeralStack  = "infra/stacks/herdr/ephemeral"
	// VarsFile is the git-ignored tfvars file of the ephemeral stack, written from its config output before
	// every change.
	VarsFile = EphemeralStack + "/ephemeral.auto.tfvars.json"
	// Service is the compose service with tofu, terramate and upctl.
	Service = "tofu"
)

// ErrNotCheckout is returned when the directory isn't the root of the OpenTofu checkout.
var ErrNotCheckout = errors.New("not the OpenTofu checkout")

// readScript prints, as one JSON document, `upctl server list` (when its first argument is true) and the
// outputs of every stack given after it: {"servers": ..., "stacks": {"<stack>": ...}}. One container for
// everything a command reads; a stack that was never applied prints {}.
const readScript = `servers=$1; shift
printf '{"servers":'
if [ "$servers" = true ]; then upctl server list -o json; else printf null; fi
printf ',"stacks":{'
sep=
for stack; do
  tofu -chdir="$stack" init -input=false >/dev/null
  printf '%s"%s":' "$sep" "$stack"
  tofu -chdir="$stack" output -json
  sep=,
done
printf '}}'
`

// Checkout is the root of the OpenTofu checkout. Its tools run in the compose service Service, under
// `op run` with OpEnvFile, as the tasks of the checkout run them.
type Checkout struct {
	Dir       string
	OpEnvFile string
	Runner    Runner
}

// Snapshot is what Read returned: the servers, when asked for, and the outputs per stack.
type Snapshot struct {
	Servers []herdr.Server
	Stacks  map[string]herdr.Outputs
}

// List returns the given stacks of the snapshot, with their directory name as lifecycle.
func (s Snapshot) List(stacks ...string) []herdr.Stack {
	list := make([]herdr.Stack, 0, len(stacks))
	for _, stack := range stacks {
		list = append(list, herdr.Stack{Lifecycle: path.Base(stack), Outputs: s.Stacks[stack]})
	}

	return list
}

// Check fails when Dir doesn't look like the OpenTofu checkout, before anything runs.
func (c Checkout) Check() error {
	for _, p := range []string{EphemeralStack, c.OpEnvFile} {
		if _, err := os.Stat(filepath.Join(c.Dir, p)); err != nil {
			return fmt.Errorf("%w: %s has no %s; run herdrctl from its root or pass --dir", ErrNotCheckout, c.Dir, p)
		}
	}

	return nil
}

// container runs args in the tofu service. Without tty the container gets no terminal, so its stdout is
// exactly what the command printed.
func (c Checkout) container(tty bool, args ...string) Command {
	a := []string{"run", "--no-masking", "--env-file=" + c.OpEnvFile, "--", "docker", "compose", "run", "--rm", "--quiet"}
	if !tty {
		a = append(a, "-T")
	}

	return Command{Dir: c.Dir, Name: "op", Args: append(append(a, Service), args...)}
}

// Read returns the outputs of stacks, and the servers in the UpCloud account when servers is set. It fails
// when a state can't be read, so an unreadable state is never taken for an empty one.
func (c Checkout) Read(ctx context.Context, servers bool, stacks ...string) (Snapshot, error) {
	args := append([]string{"sh", "-ec", readScript, "sh", strconv.FormatBool(servers)}, stacks...)

	out, err := c.Runner.Output(ctx, c.container(false, args...))
	if err != nil {
		return Snapshot{}, fmt.Errorf("read the herdr stacks: %w", err)
	}

	var raw struct {
		Servers json.RawMessage            `json:"servers"`
		Stacks  map[string]json.RawMessage `json:"stacks"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return Snapshot{}, fmt.Errorf("read the herdr stacks: %w", err)
	}

	snap := Snapshot{Stacks: make(map[string]herdr.Outputs, len(stacks))}

	if servers {
		if snap.Servers, err = herdr.ParseServers(raw.Servers); err != nil {
			return Snapshot{}, err
		}
	}

	for _, stack := range stacks {
		data, ok := raw.Stacks[stack]
		if !ok {
			return Snapshot{}, fmt.Errorf("read the herdr stacks: no outputs for %s", stack)
		}

		outputs, err := herdr.ParseOutputs(data)
		if err != nil {
			return Snapshot{}, fmt.Errorf("%s: %w", stack, err)
		}

		snap.Stacks[stack] = outputs
	}

	return snap, nil
}

// WriteVars writes cfg to the ephemeral stack's tfvars file, which the next apply reads.
func (c Checkout) WriteVars(cfg herdr.Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", VarsFile, err)
	}

	if err := os.WriteFile(filepath.Join(c.Dir, VarsFile), append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", VarsFile, err)
	}

	return nil
}

// Apply applies the ephemeral stack through terramate. hardDelete lifts prevent_destroy on the home volumes;
// autoApprove applies without asking.
func (c Checkout) Apply(ctx context.Context, hardDelete, autoApprove bool) error {
	args := []string{
		"terramate", "run", "--chdir", EphemeralStack, "--disable-safeguards=git-out-of-sync", "--",
		"env", "TF_VAR_hard_delete=" + strconv.FormatBool(hardDelete), "tofu", "apply", "-input=true",
	}
	if autoApprove {
		args = append(args, "-auto-approve")
	}

	if err := c.Runner.Run(ctx, c.container(true, args...)); err != nil {
		return fmt.Errorf("apply %s: %w", EphemeralStack, err)
	}

	return nil
}

// Power runs `upctl server <action> <uuid>`, action being stop or start.
func (c Checkout) Power(ctx context.Context, action, uuid string) error {
	if err := c.Runner.Run(ctx, c.container(true, "upctl", "server", action, uuid)); err != nil {
		return fmt.Errorf("%s server %s: %w", action, uuid, err)
	}

	return nil
}

// Secret returns the variable name of envFile, a 1Password env file of the checkout, resolved by `op run` on
// the host.
func (c Checkout) Secret(ctx context.Context, envFile, name string) (string, error) {
	out, err := c.Runner.Output(ctx, Command{
		Dir:  c.Dir,
		Name: "op",
		Args: []string{"run", "--no-masking", "--env-file=" + envFile, "--", "printenv", name},
	})
	if err != nil {
		return "", fmt.Errorf("read %s from %s: %w", name, envFile, err)
	}

	value := strings.TrimSpace(string(out))
	if value == "" {
		return "", fmt.Errorf("read %s from %s: empty", name, envFile)
	}

	return value, nil
}
