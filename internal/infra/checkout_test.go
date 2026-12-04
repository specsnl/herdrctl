package infra_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/specsnl/herdrctl/internal/herdr"
	"github.com/specsnl/herdrctl/internal/infra"
	"github.com/specsnl/herdrctl/internal/infra/infratest"
)

// checkoutDir is a directory shaped like the OpenTofu checkout.
func checkoutDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, infra.EphemeralStack), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "op.env"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	return dir
}

var containerPrefix = []string{"run", "--no-masking", "--env-file=op.env", "--", "docker", "compose", "run", "--rm", "--quiet"}

func TestCheck(t *testing.T) {
	dir := checkoutDir(t)

	if err := (infra.Checkout{Dir: dir, OpEnvFile: "op.env"}).Check(); err != nil {
		t.Errorf("Check of a checkout: %v", err)
	}

	if err := (infra.Checkout{Dir: dir, OpEnvFile: "missing.env"}).Check(); !errors.Is(err, infra.ErrNotCheckout) {
		t.Errorf("Check without the env file: %v, want ErrNotCheckout", err)
	}

	if err := (infra.Checkout{Dir: t.TempDir(), OpEnvFile: "op.env"}).Check(); !errors.Is(err, infra.ErrNotCheckout) {
		t.Errorf("Check of another directory: %v, want ErrNotCheckout", err)
	}
}

func TestRead(t *testing.T) {
	runner := &infratest.Runner{Handle: func(infratest.Call) ([]byte, error) {
		return infratest.ReadOutput(`{"servers":[{"uuid":"00-t1","hostname":"herdr-t1","state":"started"}]}`, map[string]string{
			infra.PersistentStack: `{}`,
			infra.EphemeralStack:  `{"servers":{"value":{"herdr-t1":"00-t1"}}}`,
		}), nil
	}}
	c := infra.Checkout{Dir: "/co", OpEnvFile: "op.env", Runner: runner}

	snap, err := c.Read(context.Background(), true, infra.PersistentStack, infra.EphemeralStack)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}

	if len(snap.Servers) != 1 || snap.Servers[0].Hostname != "herdr-t1" {
		t.Errorf("servers = %+v", snap.Servers)
	}

	list := snap.List(infra.PersistentStack, infra.EphemeralStack)
	if list[0].Lifecycle != "persistent" || list[1].Lifecycle != "ephemeral" || list[1].Outputs.Servers["herdr-t1"] != "00-t1" {
		t.Errorf("stacks = %+v", list)
	}

	calls := runner.Calls()
	if len(calls) != 1 || calls[0].Interactive || calls[0].Command.Dir != "/co" || calls[0].Command.Name != "op" {
		t.Fatalf("calls = %+v, want one captured op call in the checkout", calls)
	}

	want := append(slices.Clone(containerPrefix), "-T", "tofu", "sh", "-ec")
	if got := calls[0].Command.Args[:len(want)]; !slices.Equal(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}

	if got := calls[0].Command.Args[len(want)+1:]; !slices.Equal(got, []string{"sh", "true", infra.PersistentStack, infra.EphemeralStack}) {
		t.Errorf("script args = %q", got)
	}
}

func TestRead_Errors(t *testing.T) {
	for name, handle := range map[string]func(infratest.Call) ([]byte, error){
		"the container fails": func(infratest.Call) ([]byte, error) { return nil, errors.New("exit status 1") },
		"no JSON":             func(infratest.Call) ([]byte, error) { return []byte("oops"), nil },
		"a stack is missing": func(infratest.Call) ([]byte, error) {
			return infratest.ReadOutput("", map[string]string{infra.PersistentStack: `{}`}), nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := infra.Checkout{Dir: "/co", OpEnvFile: "op.env", Runner: &infratest.Runner{Handle: handle}}
			if _, err := c.Read(context.Background(), false, infra.PersistentStack, infra.EphemeralStack); err == nil {
				t.Fatal("want an error: an unreadable state must never pass for an empty one")
			}
		})
	}
}

// fakeTools puts fake tofu and upctl scripts first on PATH.
func fakeTools(t *testing.T, tofu string) {
	t.Helper()

	bin := t.TempDir()
	for name, body := range map[string]string{
		"tofu":  tofu,
		"upctl": `echo '{"servers":[{"uuid":"00-t1","hostname":"herdr-t1"}]}'`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// The script itself, run by sh against fake tools: init's output is dropped, and the outputs come back as one
// document that Read parses.
func TestReadScript(t *testing.T) {
	fakeTools(t, `case $2 in
  init) echo "Initializing the backend..." ;;
  output) case $1 in
      -chdir=infra/stacks/herdr/persistent) echo '{}' ;;
      *) printf '{\n  "servers": {"value": {"herdr-t1": "00-t1"}}\n}\n' ;;
    esac ;;
esac`)

	var stderr bytes.Buffer

	runner := infra.ExecRunner{Stderr: &stderr}
	c := infra.Checkout{Runner: scriptRunner{runner}}

	snap, err := c.Read(context.Background(), true, infra.PersistentStack, infra.EphemeralStack)
	if err != nil {
		t.Fatalf("Read: %v (stderr: %s)", err, stderr.String())
	}

	if snap.Servers[0].UUID != "00-t1" || snap.Stacks[infra.EphemeralStack].Servers["herdr-t1"] != "00-t1" {
		t.Errorf("snapshot = %+v", snap)
	}

	snap, err = c.Read(context.Background(), false, infra.EphemeralStack)
	if err != nil || snap.Servers != nil {
		t.Errorf("Read without servers = %+v, %v", snap, err)
	}
}

func TestReadScript_FailingOutput(t *testing.T) {
	fakeTools(t, `[ "$2" = output ] && { echo 'state locked' >&2; exit 1; }; true`)

	c := infra.Checkout{Runner: scriptRunner{infra.ExecRunner{Stderr: &bytes.Buffer{}}}}
	if _, err := c.Read(context.Background(), false, infra.EphemeralStack); err == nil {
		t.Fatal("want an error when tofu output fails")
	}
}

// scriptRunner runs the inner command of a container call directly, as the container would.
type scriptRunner struct{ infra.ExecRunner }

func (r scriptRunner) Output(ctx context.Context, c infra.Command) ([]byte, error) {
	inner := infratest.Inner(c)

	return r.ExecRunner.Output(ctx, infra.Command{Name: inner[0], Args: inner[1:]})
}

func TestWriteVars(t *testing.T) {
	dir := checkoutDir(t)

	cfg, err := herdr.ParseConfig([]byte(`{"machines":{"herdr-t1":{"owner":"ilyes"}}}`))
	if err != nil {
		t.Fatal(err)
	}

	if err := (infra.Checkout{Dir: dir}).WriteVars(cfg); err != nil {
		t.Fatalf("WriteVars: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(dir, infra.VarsFile))
	if err != nil {
		t.Fatal(err)
	}

	want := "{\n  \"machines\": {\n    \"herdr-t1\": {\n      \"owner\": \"ilyes\"\n    }\n  },\n  \"retained_homes\": {}\n}\n"
	if string(got) != want {
		t.Errorf("tfvars =\n%s\nwant\n%s", got, want)
	}
}

func TestApply(t *testing.T) {
	for _, tc := range []struct {
		hard, yes bool
		tail      []string
	}{
		{tail: []string{"TF_VAR_hard_delete=false", "tofu", "apply", "-input=true"}},
		{hard: true, yes: true, tail: []string{"TF_VAR_hard_delete=true", "tofu", "apply", "-input=true", "-auto-approve"}},
	} {
		runner := &infratest.Runner{}
		if err := (infra.Checkout{Dir: "/co", OpEnvFile: "op.env", Runner: runner}).Apply(context.Background(), tc.hard, tc.yes); err != nil {
			t.Fatalf("Apply: %v", err)
		}

		call := runner.Calls()[0]

		want := append(slices.Clone(containerPrefix), "tofu", "terramate", "run", "--chdir", infra.EphemeralStack,
			"--disable-safeguards=git-out-of-sync", "--", "env")
		want = append(want, tc.tail...)

		if !call.Interactive || !slices.Equal(call.Command.Args, want) {
			t.Errorf("apply = %v %q\nwant interactive %q", call.Interactive, call.Command.Args, want)
		}
	}

	failing := &infratest.Runner{Handle: func(infratest.Call) ([]byte, error) { return nil, errors.New("exit status 1") }}
	if err := (infra.Checkout{Runner: failing}).Apply(context.Background(), false, false); err == nil {
		t.Error("want the apply's error")
	}
}

func TestPower(t *testing.T) {
	runner := &infratest.Runner{}
	if err := (infra.Checkout{Dir: "/co", OpEnvFile: "op.env", Runner: runner}).Power(context.Background(), "stop", "00-t1"); err != nil {
		t.Fatalf("Power: %v", err)
	}

	call := runner.Calls()[0]
	if !call.Interactive || !slices.Equal(call.Inner(), []string{"upctl", "server", "stop", "00-t1"}) {
		t.Errorf("call = %+v", call)
	}
}

func TestSecret(t *testing.T) {
	runner := &infratest.Runner{Handle: func(infratest.Call) ([]byte, error) { return []byte("tskey-api-x\n"), nil }}
	c := infra.Checkout{Dir: "/co", Runner: runner}

	got, err := c.Secret(context.Background(), "op.tailscale.env", "TAILSCALE_API_KEY")
	if err != nil || got != "tskey-api-x" {
		t.Fatalf("Secret = %q, %v", got, err)
	}

	want := infra.Command{Dir: "/co", Name: "op", Args: []string{"run", "--no-masking", "--env-file=op.tailscale.env", "--", "printenv", "TAILSCALE_API_KEY"}}
	if call := runner.Calls()[0]; call.Interactive || call.Command.String() != want.String() || call.Command.Dir != "/co" {
		t.Errorf("call = %+v, want %+v", call, want)
	}

	empty := &infratest.Runner{Handle: func(infratest.Call) ([]byte, error) { return []byte("\n"), nil }}
	if _, err := (infra.Checkout{Runner: empty}).Secret(context.Background(), "f", "X"); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("Secret of an empty value: %v, want an error", err)
	}
}
