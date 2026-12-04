package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/specsnl/herdrctl/internal/herdr"
	"github.com/specsnl/herdrctl/internal/infra"
)

// newPowerCmd is stop or start: by the server UUID from the stack outputs, never by hostname, which a server
// outside the herdr stacks can share.
func newPowerCmd(o *options, action, short string) *cobra.Command {
	return &cobra.Command{
		Use:   action + " NAME",
		Short: short,
		Long:  short + `, persistent or ephemeral, by its server UUID from the stack outputs.`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			m, err := hostname(args)
			if err != nil {
				return err
			}

			c, err := o.checkout(cmd)
			if err != nil {
				return err
			}

			snap, err := c.Read(cmd.Context(), false, infra.PersistentStack, infra.EphemeralStack)
			if err != nil {
				return err
			}

			uuid, ok := herdr.ServerUUID(snap.List(infra.PersistentStack, infra.EphemeralStack), m)
			if !ok {
				return fmt.Errorf("%s: %w; see: herdrctl ls", m, errNoServer)
			}

			return c.Power(cmd.Context(), action, uuid)
		},
	}
}
