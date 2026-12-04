// Package cmd is the herdrctl command tree.
//
// # No os.Exit here
//
// Commands return errors; main prints them and turns them into the exit code.
// os.Exit skips deferred cleanup, so calling it inside a command would leave
// writers unflushed.
package cmd

import (
	"net/http"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/specsnl/herdrctl/internal/infra"
)

const flagVersion = "version"

// Execute builds the command tree and runs it against the process's arguments
// and streams.
func Execute() error {
	return NewRootCmd().Execute()
}

// deps is what the commands reach outside the process. The tests replace every part.
type deps struct {
	// runner runs the tools; nil runs them as processes on the command's streams.
	runner infra.Runner
	getenv func(string) string
	// tailscaleURL is the Tailscale API; empty is the real one.
	tailscaleURL string
	httpClient   *http.Client
	// location is the time zone autostop shows times in; nil is the local one.
	location *time.Location
}

// NewRootCmd builds the herdrctl root command, with every subcommand
// attached.
//
// Exported because a test drives the tree the way main does — build it, point
// cmd.SetOut/SetErr at buffers, execute — and that is the only way to assert
// what reaches each stream.
func NewRootCmd() *cobra.Command {
	return newRootCmd(deps{getenv: os.Getenv})
}

func newRootCmd(d deps) *cobra.Command {
	o := &options{deps: d}

	cmd := &cobra.Command{
		Use:   "herdrctl",
		Short: "Create, delete, start, stop and list herdr machines on UpCloud",
		Long: `Create, delete, start, stop and list herdr machines on UpCloud.

herdrctl runs from the root of the OpenTofu checkout that holds the herdr
stacks (or --dir). It runs tofu, terramate and upctl in that checkout's tofu
compose service, under "op run" with its 1Password env file (--op-env-file),
so it needs Docker and the 1Password CLI, and nothing else of the checkout's
tools.

A NAME is t1 or herdr-t1; both mean the machine herdr-t1.`,

		// Without SilenceUsage every runtime failure appends the full usage block
		// after the message. Usage helps with a bad flag, not with a failed run.
		SilenceUsage: true,

		// Without SilenceErrors Cobra prints its own "Error: ..." line in addition
		// to main's. main owns the single print.
		SilenceErrors: true,

		// The root has a RunE only so that --version has somewhere to be handled.
		// Without the flag it prints the help. Args stays nil so Cobra's legacy
		// validator keeps rejecting an unknown subcommand rather than silently
		// showing help for it.
		RunE: func(cmd *cobra.Command, _ []string) error {
			if version, _ := cmd.Flags().GetBool(flagVersion); version {
				writeVersion(cmd.OutOrStdout(), true)

				return nil
			}

			return cmd.Help()
		},
	}

	// Local, not persistent: --version answers for the binary, not for a
	// subcommand.
	//
	// Reimplemented rather than enabled with cmd.Version, because Cobra's
	// built-in flag renders through its own template. Going through writeVersion
	// is what keeps --version and `version --dont-prettify` byte-identical.
	cmd.Flags().Bool(flagVersion, false, "Print the version and exit (same as: version --dont-prettify)")

	cmd.PersistentFlags().StringVar(&o.dir, "dir", envOr(d.getenv, envDir, "."),
		"The root of the OpenTofu checkout (env "+envDir+")")
	cmd.PersistentFlags().StringVar(&o.opEnvFile, "op-env-file", "op.env",
		"The checkout's 1Password env file for tofu, terramate and upctl, relative to --dir")

	cmd.AddCommand(
		newVersionCmd(),
		newLsCmd(o),
		newUpCmd(o),
		newDeleteCmd(o),
		newHomeCmd(o),
		newPowerCmd(o, "stop", "Stop a herdr machine; a Cloud Native plan then bills no CPU or memory"),
		newPowerCmd(o, "start", "Start a stopped herdr machine"),
		newAutostopCmd(o),
	)

	return cmd
}
