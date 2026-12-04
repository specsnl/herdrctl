package cmd

import (
	"context"
	"strings"

	"github.com/spf13/cobra"

	"github.com/specsnl/herdrctl/internal/herdr"
	"github.com/specsnl/herdrctl/internal/infra"
	"github.com/specsnl/herdrctl/internal/tailscale"
)

func newDeleteCmd(o *options) *cobra.Command {
	var (
		purge            bool
		yes              bool
		ansibleDir       string
		tailscaleEnvFile string
	)

	cmd := &cobra.Command{
		Use:   "delete NAME",
		Short: "Delete an ephemeral herdr machine, keeping its home volume",
		Long: `Delete the ephemeral machine herdr-<NAME>. A home volume stays, detached, in
retained_homes: "herdrctl up NAME" gets it back, "herdrctl home rm NAME"
deletes it. --purge-home deletes the home volume too, after a confirmation;
--yes skips both that and the apply's.

Then it removes the machine's node from the tailnet through the Tailscale API,
with TAILSCALE_API_KEY, or the key read from --tailscale-env-file with
"op run". Without a working key it says so, and the node stays in the admin
console until removed there.

Last, it removes the machine's host key from the known_hosts of the Ansible
checkout (--ansible-dir): UpCloud hands the address to a later server, whose
new key would otherwise stop the playbook.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			m, err := hostname(args)
			if err != nil {
				return err
			}

			c, _, out, err := o.ephemeral(cmd, false)
			if err != nil {
				return err
			}

			// Read before the delete: the address goes with the server.
			ip := out.Machines[m].PublicIP

			cfg := out.Config

			kept, err := cfg.Delete(m, purge)
			if err != nil {
				return err
			}

			if purge && !yes {
				if err := confirm(cmd, "This deletes "+m+" AND its home volume, with all data in it. Continue?"); err != nil {
					return err
				}
			}

			if err := apply(cmd, c, cfg, purge, yes); err != nil {
				return err
			}

			if kept {
				name := herdr.Short(m)
				say(cmd, "Kept %s: herdrctl up %s brings it back, herdrctl home rm %s deletes it.", herdr.HomeTitle(m), name, name)
			}

			o.removeTailnetNode(cmd, c, tailscaleEnvFile, m)
			forgetHost(cmd, infra.Ansible{Dir: ansibleDir, Runner: o.runner(cmd)}, ip)

			return nil
		},
	}

	f := cmd.Flags()
	f.BoolVar(&purge, "purge-home", false, "Delete the home volume too, with all data in it")
	f.BoolVarP(&yes, "yes", "y", false, "Delete without asking")
	f.StringVar(&ansibleDir, "ansible-dir", o.getenv(envAnsibleDir),
		"The Ansible checkout whose known_hosts loses the machine's host key (env "+envAnsibleDir+")")
	f.StringVar(&tailscaleEnvFile, "tailscale-env-file", "op.tailscale.env",
		"The checkout's 1Password env file with "+envTailscale+", relative to --dir")

	return cmd
}

// removeTailnetNode removes m's node from the tailnet. A failure only warns: the machine is gone already, and
// the node can still be removed in the admin console.
func (o *options) removeTailnetNode(cmd *cobra.Command, c infra.Checkout, envFile, m string) {
	removed, err := o.tailnet(cmd.Context(), c, envFile, m)
	if err != nil {
		say(cmd, "Could not remove %s from the tailnet: %v\nRemove it in the Tailscale admin console.", m, err)

		return
	}

	if len(removed) == 0 {
		say(cmd, "No tailnet node named %s.", m)

		return
	}

	say(cmd, "Removed tailnet node %s (%s).", m, strings.Join(removed, ", "))
}

func (o *options) tailnet(ctx context.Context, c infra.Checkout, envFile, m string) ([]string, error) {
	key := o.getenv(envTailscale)
	if key == "" {
		var err error
		if key, err = c.Secret(ctx, envFile, envTailscale); err != nil {
			return nil, err
		}
	}

	client := tailscale.Client{BaseURL: o.tailscaleURL, Key: key, HTTP: o.httpClient}

	return client.RemoveNodes(ctx, m)
}

// forgetHost removes ip from the Ansible checkout's known_hosts. Like the tailnet, a failure only warns.
func forgetHost(cmd *cobra.Command, a infra.Ansible, ip string) {
	switch {
	case ip == "":
		return
	case a.Dir == "":
		say(cmd, "No --ansible-dir: remove %s from the Ansible checkout's known_hosts yourself.", ip)

		return
	}

	removed, err := a.ForgetHost(cmd.Context(), ip)
	if err != nil {
		say(cmd, "Could not remove %s from %s: %v", ip, a.KnownHosts(), err)

		return
	}

	if removed {
		say(cmd, "Removed %s from %s.", ip, a.KnownHosts())
	}
}
