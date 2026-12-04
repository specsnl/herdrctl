// Package infra runs the tools herdrctl drives: tofu, terramate and upctl in the OpenTofu checkout's tofu
// container under 1Password, and Task and ssh-keygen for the Ansible checkout. Every call goes through a
// Runner, so the tests replace them all with a fake.
package infra

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Command is a program to run, in Dir. Quiet drops its stderr.
type Command struct {
	Dir   string
	Name  string
	Args  []string
	Quiet bool
}

func (c Command) String() string {
	return strings.Join(append([]string{c.Name}, c.Args...), " ")
}

// Runner runs commands. Output captures stdout and passes stderr through; Run attaches the command to the
// terminal, for an apply that asks for confirmation.
type Runner interface {
	Output(ctx context.Context, c Command) ([]byte, error)
	Run(ctx context.Context, c Command) error
}

// ExecRunner runs commands as processes, with the given streams.
type ExecRunner struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Output runs c without stdin and returns its stdout.
func (r ExecRunner) Output(ctx context.Context, c Command) ([]byte, error) {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	cmd.Dir = c.Dir

	cmd.Stderr = r.Stderr
	if c.Quiet {
		cmd.Stderr = io.Discard
	}

	out, err := cmd.Output()
	if err != nil {
		return out, runError(c, err)
	}

	return out, nil
}

// Run runs c on the given streams.
func (r ExecRunner) Run(ctx context.Context, c Command) error {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	cmd.Dir = c.Dir
	cmd.Stdin = r.Stdin
	cmd.Stdout = r.Stdout
	cmd.Stderr = r.Stderr

	if err := cmd.Run(); err != nil {
		return runError(c, err)
	}

	return nil
}

func runError(c Command, err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("%s is not installed or not on PATH: %w", c.Name, err)
	}

	return fmt.Errorf("%s: %w", c.Name, err)
}
