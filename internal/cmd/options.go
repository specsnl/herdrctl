package cmd

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/specsnl/herdrctl/internal/herdr"
	"github.com/specsnl/herdrctl/internal/infra"
)

// The environment variables herdrctl reads, next to the flags they default.
const (
	envDir        = "HERDRCTL_DIR"
	envAnsibleDir = "HERDRCTL_ANSIBLE_DIR"
	envOwner      = "HERDR_OWNER"
	envTailscale  = "TAILSCALE_API_KEY"
)

var (
	errAborted      = errors.New("aborted")
	errNoServer     = errors.New("no server")
	errNameTaken    = errors.New("name taken")
	errNoAnsibleDir = errors.New("no Ansible checkout: pass --ansible-dir, set " + envAnsibleDir + ", or pass --no-playbook")
)

// options are the root's flags and the deps, shared by every command.
type options struct {
	deps

	dir       string
	opEnvFile string
}

func (o *options) runner(cmd *cobra.Command) infra.Runner {
	if o.deps.runner != nil {
		return o.deps.runner
	}

	return infra.ExecRunner{Stdin: cmd.InOrStdin(), Stdout: cmd.OutOrStdout(), Stderr: cmd.ErrOrStderr()}
}

func (o *options) location() *time.Location {
	if o.deps.location != nil {
		return o.deps.location
	}

	return time.Local
}

// checkout is the OpenTofu checkout in --dir, checked before anything runs.
func (o *options) checkout(cmd *cobra.Command) (infra.Checkout, error) {
	c := infra.Checkout{Dir: o.dir, OpEnvFile: o.opEnvFile, Runner: o.runner(cmd)}

	return c, c.Check()
}

// ephemeral reads the ephemeral stack's outputs, and the servers in the account when servers is set.
func (o *options) ephemeral(cmd *cobra.Command, servers bool) (infra.Checkout, infra.Snapshot, herdr.Outputs, error) {
	c, err := o.checkout(cmd)
	if err != nil {
		return c, infra.Snapshot{}, herdr.Outputs{}, err
	}

	snap, err := c.Read(cmd.Context(), servers, infra.EphemeralStack)
	if err != nil {
		return c, snap, herdr.Outputs{}, err
	}

	return c, snap, snap.Stacks[infra.EphemeralStack], nil
}

// apply writes cfg to the tfvars file and applies the ephemeral stack.
func apply(cmd *cobra.Command, c infra.Checkout, cfg herdr.Config, hardDelete, yes bool) error {
	if err := c.WriteVars(cfg); err != nil {
		return err
	}

	return c.Apply(cmd.Context(), hardDelete, yes)
}

// hostname is the machine a NAME argument means.
func hostname(args []string) (string, error) {
	return herdr.Hostname(args[0])
}

// confirm asks question on stderr and reads the answer from stdin. Only y or yes goes on. It reads one byte
// at a time, so nothing after the answer is taken from the apply that reads stdin next.
func confirm(cmd *cobra.Command, question string) error {
	fmt.Fprint(cmd.ErrOrStderr(), question+" [y/N] ")

	var (
		answer strings.Builder
		b      = make([]byte, 1)
	)

	for {
		n, err := cmd.InOrStdin().Read(b)
		if n == 1 {
			if b[0] == '\n' {
				break
			}

			answer.WriteByte(b[0])
		}

		if errors.Is(err, io.EOF) {
			fmt.Fprintln(cmd.ErrOrStderr())

			break
		}

		if err != nil {
			return fmt.Errorf("read the answer: %w", err)
		}
	}

	switch strings.ToLower(strings.TrimSpace(answer.String())) {
	case "y", "yes":
		return nil
	default:
		return errAborted
	}
}

func envOr(getenv func(string) string, name, fallback string) string {
	if v := getenv(name); v != "" {
		return v
	}

	return fallback
}

// say writes a diagnostic line on stderr.
func say(cmd *cobra.Command, format string, a ...any) {
	fmt.Fprintln(cmd.ErrOrStderr(), fmt.Sprintf(format, a...))
}
