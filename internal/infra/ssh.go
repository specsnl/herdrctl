package infra

import (
	"context"
	"fmt"
)

// DevUser is the user that SSH reaches a herdr machine as.
const DevUser = "code"

// SSH runs commands on a herdr machine as DevUser. Host is the machine's name, which resolves over the
// tailnet with MagicDNS, or whatever reaches it.
type SSH struct {
	Host   string
	Runner Runner
}

func (s SSH) command(args []string) Command {
	return Command{Name: "ssh", Args: append([]string{DevUser + "@" + s.Host}, args...)}
}

// Run runs args on the machine, attached to the terminal.
func (s SSH) Run(ctx context.Context, args ...string) error {
	if err := s.Runner.Run(ctx, s.command(args)); err != nil {
		return fmt.Errorf("on %s: %w", s.Host, err)
	}

	return nil
}

// Output runs args on the machine and returns their stdout.
func (s SSH) Output(ctx context.Context, args ...string) ([]byte, error) {
	out, err := s.Runner.Output(ctx, s.command(args))
	if err != nil {
		return nil, fmt.Errorf("on %s: %w", s.Host, err)
	}

	return out, nil
}
