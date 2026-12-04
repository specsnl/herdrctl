package cmd_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/specsnl/herdrctl/internal/cmd"
)

// run builds the tree the way main does, points both streams at buffers, and
// executes. If a test cannot see the output, a command wrote to
// os.Stdout/os.Stderr directly and the wiring is wrong.
func run(t *testing.T, args ...string) (string, string, error) {
	t.Helper()

	var stdout, stderr bytes.Buffer

	root := cmd.NewRootCmd()
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(args)

	err := root.Execute()

	return stdout.String(), stderr.String(), err
}

// Without the flag the root prints its help.
func TestRoot_BareInvocationPrintsHelp(t *testing.T) {
	stdout, _, err := run(t)
	if err != nil {
		t.Fatalf("bare invocation: %v", err)
	}

	if !strings.Contains(stdout, "Usage:") {
		t.Errorf("stdout = %q, want the help", stdout)
	}
}

// A RunE on the root must not turn a typo into a silent help screen.
func TestRoot_UnknownCommandStillFails(t *testing.T) {
	if _, _, err := run(t, "bogus"); err == nil {
		t.Fatal("want an error for an unknown command, got none")
	}
}

// Without SilenceUsage every runtime failure drags the usage block along;
// without SilenceErrors Cobra prints its own copy next to main's.
func TestRoot_SilencesUsageAndErrors(t *testing.T) {
	root := cmd.NewRootCmd()
	if !root.SilenceUsage || !root.SilenceErrors {
		t.Fatalf("SilenceUsage = %v, SilenceErrors = %v, want both true", root.SilenceUsage, root.SilenceErrors)
	}

	_, stderr, err := run(t, "version", "extra")
	if err == nil {
		t.Fatal("want an error, got none")
	}

	if stderr != "" {
		t.Errorf("stderr = %q, want nothing; main owns the single print", stderr)
	}
}

// --version is local to the root: a subcommand has no version of its own.
func TestRoot_VersionFlagIsNotPersistent(t *testing.T) {
	_, _, err := run(t, "version", "--version")
	if err == nil || !strings.Contains(err.Error(), "unknown flag") {
		t.Errorf("error = %v, want an unknown flag", err)
	}
}
