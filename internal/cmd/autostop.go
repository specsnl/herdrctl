package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/specsnl/herdr-autostop/status"

	"github.com/specsnl/herdrctl/internal/infra"
)

var errHours = errors.New("hours are whole numbers from 1 to 168, e.g. 2h")

func newAutostopCmd(o *options) *cobra.Command {
	var (
		idle, after string
		off, asJSON bool
		sshHost     string
	)

	cmd := &cobra.Command{
		Use:   "autostop NAME [--idle 2h | --after 8h | --off]",
		Short: "Show or set a herdr machine's autostop, over SSH",
		Long: `Show or set when a herdr machine powers itself off, with herdr-autostop on the
machine, over SSH as the dev user ` + infra.DevUser + `.

  --idle 2h    power off after 2 idle hours
  --after 8h   power off 8 hours after boot
  --off        never power off

Without a mode it only shows the status. The status is herdr-autostop's
"status --json", decoded with its status package; --json prints it as is.
The machine is reached as herdr-<NAME>, which resolves over the tailnet with
MagicDNS, or as --ssh-host.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			m, err := hostname(args)
			if err != nil {
				return err
			}

			change, err := autostopArgs(idle, after, off)
			if err != nil {
				return err
			}

			host := sshHost
			if host == "" {
				host = m
			}

			ssh := infra.SSH{Host: host, Runner: o.runner(cmd)}

			if change != nil {
				if err := ssh.Run(cmd.Context(), append([]string{"sudo", "-n", "herdr-autostop"}, change...)...); err != nil {
					return err
				}
			}

			out, err := ssh.Output(cmd.Context(), "herdr-autostop", "status", "--json")
			if err != nil {
				return err
			}

			s, err := status.Decode(bytes.NewReader(out))
			if err != nil {
				return fmt.Errorf("%s: %w", m, err)
			}

			// The bytes as they came, so fields of a later herdr-autostop release survive.
			if asJSON {
				_, err := cmd.OutOrStdout().Write(out)

				return err
			}

			writeStatus(cmd.OutOrStdout(), m, s, o.location())

			return nil
		},
	}

	f := cmd.Flags()
	f.StringVar(&idle, "idle", "", "Power off after this many idle hours, e.g. 2h")
	f.StringVar(&after, "after", "", "Power off this many hours after boot, e.g. 8h")
	f.BoolVar(&off, "off", false, "Never power off")
	f.BoolVar(&asJSON, "json", false, "Print herdr-autostop's status --json as is")
	f.StringVar(&sshHost, "ssh-host", "", "Reach the machine as this host instead of herdr-<NAME>")
	cmd.MarkFlagsMutuallyExclusive("idle", "after", "off")

	return cmd
}

// autostopArgs are the herdr-autostop arguments that set the mode; nil without a mode.
func autostopArgs(idle, after string, off bool) ([]string, error) {
	switch {
	case off:
		return []string{"disable"}, nil
	case idle != "":
		hours, err := parseHours(idle)

		return []string{"enable", "--idle", hours}, err
	case after != "":
		hours, err := parseHours(after)

		return []string{"enable", "--after", hours}, err
	}

	return nil, nil
}

// parseHours checks hours the way herdr-autostop does, so a typo fails before SSH.
func parseHours(v string) (string, error) {
	n, err := strconv.Atoi(strings.TrimSuffix(v, "h"))
	if err != nil || n < 1 || n > 168 {
		return "", fmt.Errorf("%w: %q", errHours, v)
	}

	return strconv.Itoa(n) + "h", nil
}

// writeStatus prints s as a short summary. Times show in loc; the time left is measured against the
// machine's own clock, Now.
func writeStatus(w io.Writer, m string, s status.Status, loc *time.Location) {
	hours := 0
	if s.Hours != nil {
		hours = *s.Hours
	}

	switch s.Mode {
	case status.ModeIdle:
		fmt.Fprintln(w, m+": powers off after "+plural(hours, "idle hour"))
	case status.ModeAfter:
		fmt.Fprintln(w, m+": powers off "+plural(hours, "hour")+" after boot")
	default:
		fmt.Fprintln(w, m+": autostop is off")
	}

	if s.Activity != nil {
		fmt.Fprintln(w, "  kept up by:    "+*s.Activity)
	}

	if s.Deadline != nil {
		fmt.Fprintln(w, "  powers off:    "+when(*s.Deadline, s.Now, loc))
	}

	if s.SnoozedUntil != nil {
		fmt.Fprintln(w, "  snoozed until: "+when(*s.SnoozedUntil, s.Now, loc))
	}

	if s.WarnedAt != nil {
		fmt.Fprintln(w, "  warned at:     "+time.Unix(*s.WarnedAt, 0).In(loc).Format(timeFormat))
	}
}

const timeFormat = "2006-01-02 15:04 MST"

func when(at, now int64, loc *time.Location) string {
	left := (time.Duration(at-now) * time.Second).Round(time.Minute)
	if left <= 0 {
		return time.Unix(at, 0).In(loc).Format(timeFormat) + " (due)"
	}

	return fmt.Sprintf("%s (in %s)", time.Unix(at, 0).In(loc).Format(timeFormat), hoursMinutes(left))
}

// hoursMinutes writes a whole number of minutes as 2h, 30m or 1h52m.
func hoursMinutes(d time.Duration) string {
	h, m := int(d/time.Hour), int(d%time.Hour/time.Minute)

	switch {
	case h == 0:
		return fmt.Sprintf("%dm", m)
	case m == 0:
		return fmt.Sprintf("%dh", h)
	default:
		return fmt.Sprintf("%dh%dm", h, m)
	}
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}

	return strconv.Itoa(n) + " " + unit + "s"
}
