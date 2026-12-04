// Package infratest is a fake infra.Runner for tests: it records every command and answers it with a
// handler, so nothing reaches 1Password, Docker, UpCloud or the Ansible checkout.
package infratest

import (
	"context"
	"encoding/json"
	"slices"
	"sync"

	"github.com/specsnl/herdrctl/internal/infra"
)

// Call is a recorded command. Interactive is set for Run, unset for Output.
type Call struct {
	Command     infra.Command
	Interactive bool
}

// Inner is what the call runs: the arguments after the compose service for a command in the tofu container,
// else the program and its arguments.
func (c Call) Inner() []string {
	return Inner(c.Command)
}

// Runner is a fake infra.Runner.
type Runner struct {
	// Handle answers a call; nil answers every call with no output and no error.
	Handle func(c Call) ([]byte, error)

	mu    sync.Mutex
	calls []Call
}

// Output records c and returns what Handle answers.
func (r *Runner) Output(_ context.Context, c infra.Command) ([]byte, error) {
	return r.call(Call{Command: c})
}

// Run records c and returns Handle's error.
func (r *Runner) Run(_ context.Context, c infra.Command) error {
	_, err := r.call(Call{Command: c, Interactive: true})

	return err
}

// Calls returns the recorded calls, in order.
func (r *Runner) Calls() []Call {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.calls)
}

func (r *Runner) call(c Call) ([]byte, error) {
	r.mu.Lock()
	r.calls = append(r.calls, c)
	r.mu.Unlock()

	if r.Handle == nil {
		return nil, nil
	}

	return r.Handle(c)
}

// Inner returns the arguments after the compose service for a command in the tofu container, else the
// program and its arguments.
func Inner(c infra.Command) []string {
	if c.Name == "op" {
		if i := slices.Index(c.Args, infra.Service); i >= 0 && slices.Contains(c.Args[:i], "compose") {
			return c.Args[i+1:]
		}
	}

	return append([]string{c.Name}, c.Args...)
}

// IsRead reports whether c is the read of Checkout.Read.
func IsRead(c Call) bool {
	inner := c.Inner()

	return len(inner) > 1 && inner[0] == "sh" && inner[1] == "-ec"
}

// ReadOutput is what Checkout.Read's container prints: servers is the `upctl server list -o json` output
// ("" for null), stacks the `tofu output -json` of each stack.
func ReadOutput(servers string, stacks map[string]string) []byte {
	raw := map[string]any{"servers": nil, "stacks": map[string]json.RawMessage{}}
	if servers != "" {
		raw["servers"] = json.RawMessage(servers)
	}

	for stack, outputs := range stacks {
		raw["stacks"].(map[string]json.RawMessage)[stack] = json.RawMessage(outputs)
	}

	data, err := json.Marshal(raw)
	if err != nil {
		panic(err)
	}

	return data
}
