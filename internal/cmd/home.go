package cmd

import (
	"github.com/spf13/cobra"

	"github.com/specsnl/herdrctl/internal/herdr"
	"github.com/specsnl/herdrctl/internal/infra"
)

func newHomeCmd(o *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "home",
		Short: "List and delete the home volumes of the herdr machines",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(newHomeLsCmd(o), newHomeRmCmd(o))

	return cmd
}

func newHomeLsCmd(o *options) *cobra.Command {
	return &cobra.Command{
		Use:   "ls",
		Short: "List the home volumes, attached and retained, of both stacks",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := o.checkout(cmd)
			if err != nil {
				return err
			}

			snap, err := c.Read(cmd.Context(), false, infra.PersistentStack, infra.EphemeralStack)
			if err != nil {
				return err
			}

			rows := herdr.HomeRows(snap.List(infra.PersistentStack, infra.EphemeralStack))

			return herdr.WriteTable(cmd.OutOrStdout(), herdr.HomeHeader, rows)
		},
	}
}

func newHomeRmCmd(o *options) *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:   "rm NAME",
		Short: "Delete the retained home volume of a deleted ephemeral machine",
		Long: `Delete the retained home volume of a deleted ephemeral machine, with all data
in it, after a confirmation. --yes skips both the confirmation and the apply's.`,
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

			cfg := out.Config
			if err := cfg.RemoveHome(m); err != nil {
				return err
			}

			if !yes {
				if err := confirm(cmd, "This deletes "+herdr.HomeTitle(m)+", with all data in it. Continue?"); err != nil {
					return err
				}
			}

			return apply(cmd, c, cfg, true, yes)
		},
	}

	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Delete without asking")

	return cmd
}
