package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/specsnl/herdrctl/internal/herdr"
	"github.com/specsnl/herdrctl/internal/infra"
)

func newUpCmd(o *options) *cobra.Command {
	var (
		spec       herdr.MachineSpec
		ansibleDir string
		noPlaybook bool
		yes        bool
	)

	cmd := &cobra.Command{
		Use:   "up NAME",
		Short: "Create an ephemeral herdr machine and configure it",
		Long: `Create the ephemeral machine herdr-<NAME>, then configure it with the herdr
playbook of the Ansible checkout (--ansible-dir).

Only the options given go into the machine's config, so the stack's defaults
apply to the rest. Without --keep-home the machine has no home volume and a
40 GB OS disk, both deleted with it. --keep-home adds a home volume
(--home-size GB, 30) that a delete keeps; a machine whose name has a retained
home always gets it back.

A machine that exists already is applied again unchanged, and the playbook
runs again. A name that a server outside the ephemeral stack already has is
refused: hostnames are also names in the tailnet and the inventory.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			m, err := hostname(args)
			if err != nil {
				return err
			}

			if spec.DiskGB < 0 || spec.HomeSizeGB < 0 {
				return errors.New("--disk and --home-size are sizes in GB")
			}

			if !noPlaybook && ansibleDir == "" {
				return errNoAnsibleDir
			}

			c, snap, out, err := o.ephemeral(cmd, true)
			if err != nil {
				return err
			}

			cfg := out.Config

			if taken := herdr.ServerByHostname(snap.Servers, m); len(taken) > 0 && !cfg.HasMachine(m) {
				return fmt.Errorf("%w: a server named %s already exists outside %s (%s); pick another NAME",
					errNameTaken, m, infra.EphemeralStack, strings.Join(taken, ", "))
			}

			result, err := cfg.Up(m, spec)
			if err != nil {
				return err
			}

			switch {
			case result == herdr.Unchanged:
				say(cmd, "%s exists already; applying it again unchanged.", m)
			case result == herdr.AddedWithRetainedHome && !spec.KeepHome:
				say(cmd, "%s gets its retained home back.", m)
			}

			if err := apply(cmd, c, cfg, false, yes); err != nil {
				return err
			}

			if noPlaybook {
				return nil
			}

			return infra.Ansible{Dir: ansibleDir, Runner: o.runner(cmd)}.Playbook(cmd.Context(), m)
		},
	}

	f := cmd.Flags()
	f.StringVar(&spec.Owner, "owner", o.getenv(envOwner),
		"The person the machine is for, whose SSH keys the dev user gets (env "+envOwner+")")
	f.BoolVar(&spec.KeepHome, "keep-home", false, "Add a home volume that a delete keeps, and a 10 GB OS disk")
	f.StringVar(&spec.VPN, "vpn", "", "tailscale, netbird or both (the stack's default: tailscale)")
	f.StringVar(&spec.Plan, "plan", "", "A Cloud Native plan (the stack's default: CLOUDNATIVE-4xCPU-8GB)")
	f.IntVar(&spec.DiskGB, "disk", 0, "The OS disk in GB (the stack's default: 40, or 10 with --keep-home)")
	f.IntVar(&spec.HomeSizeGB, "home-size", 0, "The home volume in GB (the stack's default: 30)")
	f.StringVar(&ansibleDir, "ansible-dir", o.getenv(envAnsibleDir),
		"The Ansible checkout whose herdr playbook configures the machine (env "+envAnsibleDir+")")
	f.BoolVar(&noPlaybook, "no-playbook", false, "Skip the playbook")
	f.BoolVarP(&yes, "yes", "y", false, "Apply without asking")

	return cmd
}
