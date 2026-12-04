package cmd

import (
	"github.com/spf13/cobra"

	"github.com/specsnl/herdrctl/internal/herdr"
	"github.com/specsnl/herdrctl/internal/infra"
)

func newLsCmd(o *options) *cobra.Command {
	return &cobra.Command{
		Use:   "ls",
		Short: "List the herdr machines of both stacks, with their power state",
		Long: `List the herdr machines of the persistent and the ephemeral stack that have
a server, with its power state and plan from UpCloud.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := o.checkout(cmd)
			if err != nil {
				return err
			}

			snap, err := c.Read(cmd.Context(), true, infra.PersistentStack, infra.EphemeralStack)
			if err != nil {
				return err
			}

			rows := herdr.MachineRows(snap.List(infra.PersistentStack, infra.EphemeralStack), snap.Servers)

			return herdr.WriteTable(cmd.OutOrStdout(), herdr.MachineHeader, rows)
		},
	}
}
