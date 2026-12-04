package infra_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/specsnl/herdrctl/internal/infra"
	"github.com/specsnl/herdrctl/internal/infra/infratest"
)

func TestExecRunner_Output(t *testing.T) {
	var stderr bytes.Buffer

	r := infra.ExecRunner{Stderr: &stderr}

	out, err := r.Output(context.Background(), infra.Command{Name: "sh", Args: []string{"-c", "pwd; echo err >&2"}, Dir: "/"})
	if err != nil || string(out) != "/\n" || stderr.String() != "err\n" {
		t.Fatalf("Output = %q, %v; stderr %q", out, err, stderr.String())
	}

	stderr.Reset()

	if _, err := r.Output(context.Background(), infra.Command{Name: "sh", Args: []string{"-c", "echo err >&2"}, Quiet: true}); err != nil || stderr.Len() != 0 {
		t.Errorf("quiet Output: %v, stderr %q", err, stderr.String())
	}

	if _, err := r.Output(context.Background(), infra.Command{Name: "sh", Args: []string{"-c", "exit 3"}}); err == nil {
		t.Error("want an error for a failing command")
	}
}

func TestExecRunner_Run(t *testing.T) {
	var stdout, stderr bytes.Buffer

	r := infra.ExecRunner{Stdin: strings.NewReader("yes\n"), Stdout: &stdout, Stderr: &stderr}
	if err := r.Run(context.Background(), infra.Command{Name: "sh", Args: []string{"-c", "read a; echo got $a; echo e >&2"}}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if stdout.String() != "got yes\n" || stderr.String() != "e\n" {
		t.Errorf("stdout %q, stderr %q", stdout.String(), stderr.String())
	}
}

func TestExecRunner_NotInstalled(t *testing.T) {
	err := infra.ExecRunner{}.Run(context.Background(), infra.Command{Name: "herdrctl-no-such-tool"})
	if !errors.Is(err, exec.ErrNotFound) || !strings.Contains(err.Error(), "not installed") {
		t.Errorf("Run of a missing tool: %v", err)
	}
}

func TestAnsible_Playbook(t *testing.T) {
	runner := &infratest.Runner{}
	if err := (infra.Ansible{Dir: "/ansible", Runner: runner}).Playbook(context.Background(), "herdr-t1"); err != nil {
		t.Fatalf("Playbook: %v", err)
	}

	call := runner.Calls()[0]
	if want := []string{"task", "-d", "/ansible", "playbook:herdr", "--", "--limit", "herdr-t1"}; !call.Interactive || !slices.Equal(call.Inner(), want) {
		t.Errorf("call = %+v, want interactive %q", call, want)
	}
}

func TestAnsible_ForgetHost(t *testing.T) {
	dir := t.TempDir()
	runner := &infratest.Runner{}
	a := infra.Ansible{Dir: dir, Runner: runner}

	removed, err := a.ForgetHost(context.Background(), "203.0.113.1")
	if err != nil || removed || len(runner.Calls()) != 0 {
		t.Fatalf("ForgetHost without known_hosts = %v, %v, calls %v; want a no-op", removed, err, runner.Calls())
	}

	for _, name := range []string{"known_hosts", "known_hosts.old"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	removed, err = a.ForgetHost(context.Background(), "203.0.113.1")
	if err != nil || !removed {
		t.Fatalf("ForgetHost = %v, %v", removed, err)
	}

	call := runner.Calls()[0]
	if want := []string{"ssh-keygen", "-f", a.KnownHosts(), "-R", "203.0.113.1"}; !slices.Equal(call.Inner(), want) || !call.Command.Quiet {
		t.Errorf("call = %+v, want quiet %q", call, want)
	}

	if _, err := os.Stat(filepath.Join(dir, "known_hosts.old")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("known_hosts.old is still there: %v", err)
	}
}
