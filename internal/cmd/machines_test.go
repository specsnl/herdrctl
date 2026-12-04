package cmd

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/specsnl/herdrctl/internal/herdr"
	"github.com/specsnl/herdrctl/internal/infra"
)

// compact re-encodes a tfvars file, so a test compares it on one line.
func compact(t *testing.T, vars string) string {
	t.Helper()

	var v any
	if err := json.Unmarshal([]byte(vars), &v); err != nil {
		t.Fatalf("tfvars: %v", err)
	}

	data, _ := json.Marshal(v)

	return string(data)
}

func (h *harness) wantVars(want string) {
	h.t.Helper()

	if len(h.vars) != 1 {
		h.t.Fatalf("applies = %d, want 1", len(h.vars))
	}

	if got := compact(h.t, h.vars[0]); got != compact(h.t, want) {
		h.t.Errorf("tfvars =\n  %s\nwant\n  %s", got, compact(h.t, want))
	}
}

const (
	t1 = `"herdr-t1":{"owner":"ilyes","home":"keep","home_size_gb":40,"plan":"CLOUDNATIVE-4xCPU-8GB"}`
	t2 = `"herdr-t2":{"owner":"anna","home":"none"}`
	t3 = `"herdr-t3":{"home_size_gb":50}`
)

func TestLs(t *testing.T) {
	h := newHarness(t)

	stdout, stderr, err := h.run("ls")
	if err != nil {
		t.Fatalf("ls: %v", err)
	}

	want := "" +
		"MACHINE      LIFECYCLE   STATE    PLAN                    PUBLIC IP    VPN        OWNER  HOME\n" +
		"herdr-ilyes  persistent  stopped  CLOUDNATIVE-4xCPU-8GB   203.0.113.9  tailscale  ilyes  home\n" +
		"herdr-t1     ephemeral   started  CLOUDNATIVE-4xCPU-8GB   203.0.113.1  tailscale  ilyes  home\n" +
		"herdr-t2     ephemeral   started  CLOUDNATIVE-8xCPU-16GB  203.0.113.2  both       anna   -\n"
	if stdout != want || stderr != "" {
		t.Errorf("stdout =\n%s\nwant\n%s\nstderr = %q", stdout, want, stderr)
	}

	h.wantCalls("read true " + infra.PersistentStack + " " + infra.EphemeralStack)
}

func TestHomeLs(t *testing.T) {
	h := newHarness(t)

	stdout, _, err := h.run("home", "ls")
	if err != nil {
		t.Fatalf("home ls: %v", err)
	}

	want := "" +
		"HOME              LIFECYCLE   SIZE   MACHINE      STORAGE\n" +
		"herdr-home-ilyes  persistent  40 GB  herdr-ilyes  01-home-ilyes\n" +
		"herdr-home-t1     ephemeral   40 GB  herdr-t1     01-home-t1\n" +
		"herdr-home-t3     ephemeral   50 GB  retained     01-home-t3\n"
	if stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", stdout, want)
	}

	h.wantCalls(readBoth)
}

func TestUp_New(t *testing.T) {
	h := newHarness(t)

	_, stderr, err := h.run("up", "t5", "--owner", "ilyes", "--ansible-dir", h.ansible)
	if err != nil {
		t.Fatalf("up: %v", err)
	}

	if stderr != "" {
		t.Errorf("stderr = %q", stderr)
	}

	h.wantVars(`{"machines":{` + t1 + `,` + t2 + `,"herdr-t5":{"owner":"ilyes"}},"retained_homes":{` + t3 + `}}`)
	h.wantCalls(readEphemeralServers, applyCall, "task -d "+h.ansible+" playbook:herdr -- --limit herdr-t5")
}

func TestUp_OptionsFromEnvAndFlags(t *testing.T) {
	h := newHarness(t)
	h.env[envOwner] = "anna"
	h.env[envAnsibleDir] = h.ansible

	_, _, err := h.run("up", "herdr-t5", "--yes", "--keep-home", "--home-size", "60", "--vpn", "both",
		"--plan", "CLOUDNATIVE-8xCPU-16GB", "--disk", "20")
	if err != nil {
		t.Fatalf("up: %v", err)
	}

	h.wantVars(`{"machines":{` + t1 + `,` + t2 + `,"herdr-t5":{"owner":"anna","home":"keep","home_size_gb":60,` +
		`"vpn":"both","plan":"CLOUDNATIVE-8xCPU-16GB","disk_size":20}},"retained_homes":{` + t3 + `}}`)
	h.wantCalls(readEphemeralServers, applyCall+" -auto-approve", "task -d "+h.ansible+" playbook:herdr -- --limit herdr-t5")
}

func TestUp_Existing(t *testing.T) {
	h := newHarness(t)

	_, stderr, err := h.run("up", "t1", "--no-playbook")
	if err != nil {
		t.Fatalf("up: %v", err)
	}

	if !strings.Contains(stderr, "herdr-t1 exists already; applying it again unchanged.") {
		t.Errorf("stderr = %q", stderr)
	}

	h.wantVars(`{"machines":{` + t1 + `,` + t2 + `},"retained_homes":{` + t3 + `}}`)
	h.wantCalls(readEphemeralServers, applyCall)
}

func TestUp_RetainedHome(t *testing.T) {
	h := newHarness(t)

	_, stderr, err := h.run("up", "t3", "--owner", "ilyes", "--home-size", "99", "--no-playbook")
	if err != nil {
		t.Fatalf("up: %v", err)
	}

	if !strings.Contains(stderr, "herdr-t3 gets its retained home back.") {
		t.Errorf("stderr = %q", stderr)
	}

	h.wantVars(`{"machines":{` + t1 + `,` + t2 + `,"herdr-t3":{"owner":"ilyes","home":"keep","home_size_gb":50}},"retained_homes":{}}`)
}

func TestUp_Refused(t *testing.T) {
	notCheckout := t.TempDir()

	for _, tc := range []struct {
		name  string
		args  []string
		want  error
		calls int
	}{
		{name: "a name a server outside the stack has", args: []string{"up", "web", "--owner", "ilyes", "--no-playbook"}, want: errNameTaken, calls: 1},
		{name: "no owner", args: []string{"up", "t5", "--no-playbook"}, want: herdr.ErrOwnerRequired, calls: 1},
		{name: "no Ansible checkout", args: []string{"up", "t5", "--owner", "ilyes"}, want: errNoAnsibleDir},
		{name: "a bad name", args: []string{"up", "T5", "--owner", "ilyes", "--no-playbook"}, want: herdr.ErrInvalidName},
		{name: "not the checkout", args: []string{"--dir", notCheckout, "up", "t5", "--owner", "ilyes", "--no-playbook"}, want: infra.ErrNotCheckout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)

			_, _, err := h.run(tc.args...)
			if !errors.Is(err, tc.want) {
				t.Fatalf("up: %v, want %v", err, tc.want)
			}

			if n := len(h.runner.Calls()); n != tc.calls || len(h.vars) != 0 {
				t.Errorf("calls %v, applies %d; want %d calls and no apply", h.calls(), len(h.vars), tc.calls)
			}
		})
	}
}

func TestUp_NegativeSize(t *testing.T) {
	h := newHarness(t)

	if _, _, err := h.run("up", "t5", "--owner", "ilyes", "--disk", "-1", "--no-playbook"); err == nil {
		t.Fatal("want an error for a negative disk")
	}
}

func TestUp_FailedApplySkipsPlaybook(t *testing.T) {
	h := newHarness(t)
	h.applyErr = errors.New("exit status 1")

	if _, _, err := h.run("up", "t5", "--owner", "ilyes", "--ansible-dir", h.ansible); err == nil {
		t.Fatal("want the apply's error")
	}

	h.wantCalls(readEphemeralServers, applyCall)
}

func (h *harness) knownHosts() {
	h.t.Helper()

	if err := os.WriteFile(filepath.Join(h.ansible, "known_hosts"), []byte("203.0.113.1 ssh-ed25519 AAAA\n"), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

func TestDelete_KeepsHome(t *testing.T) {
	h := newHarness(t)
	h.env[envTailscale] = tailscaleKey
	h.knownHosts()

	_, stderr, err := h.run("delete", "t1", "--ansible-dir", h.ansible)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}

	h.wantVars(`{"machines":{` + t2 + `},"retained_homes":{"herdr-t1":{"home_size_gb":40},` + t3 + `}}`)

	knownHosts := filepath.Join(h.ansible, "known_hosts")
	h.wantCalls(readEphemeral, applyCall, "ssh-keygen -f "+knownHosts+" -R 203.0.113.1")

	for _, want := range []string{
		"Kept herdr-home-t1: herdrctl up t1 brings it back, herdrctl home rm t1 deletes it.",
		"Removed tailnet node herdr-t1 (n1).",
		"Removed 203.0.113.1 from " + knownHosts + ".",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}
	}

	if !slices.Equal(h.tsDelete, []string{"n1"}) {
		t.Errorf("tailnet deletes = %v", h.tsDelete)
	}
}

func TestDelete_TailscaleKeyFromOp(t *testing.T) {
	h := newHarness(t)

	_, stderr, err := h.run("delete", "t2")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}

	h.wantVars(`{"machines":{` + t1 + `},"retained_homes":{` + t3 + `}}`)
	h.wantCalls(readEphemeral, applyCall, "op run --no-masking --env-file=op.tailscale.env -- printenv TAILSCALE_API_KEY")

	if calls := h.runner.Calls(); calls[2].Command.Dir != h.dir {
		t.Errorf("op ran in %q, want the checkout", calls[2].Command.Dir)
	}

	for _, want := range []string{"No tailnet node named herdr-t2.", "No --ansible-dir: remove 203.0.113.2"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}
	}

	if strings.Contains(stderr, "Kept") {
		t.Errorf("stderr = %q: a machine without a home keeps nothing", stderr)
	}
}

func TestDelete_TailscaleFailureOnlyWarns(t *testing.T) {
	h := newHarness(t)
	h.env[envTailscale] = "tskey-api-revoked"

	_, stderr, err := h.run("delete", "t1")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}

	if !strings.Contains(stderr, "Could not remove herdr-t1 from the tailnet") || !strings.Contains(stderr, "admin console") {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestDelete_Purge(t *testing.T) {
	for _, tc := range []struct {
		name, stdin string
		args        []string
		wantErr     error
		wantApply   string
	}{
		{name: "confirmed", stdin: "y\n", wantApply: applyHardCall},
		{name: "confirmed with yes", stdin: "YES\nleft for the apply", wantApply: applyHardCall},
		{name: "--yes", args: []string{"--yes"}, wantApply: applyHardCall + " -auto-approve"},
		{name: "declined", stdin: "n\n", wantErr: errAborted},
		{name: "no answer", stdin: "", wantErr: errAborted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.env[envTailscale] = tailscaleKey
			h.stdin = tc.stdin

			_, stderr, err := h.run(append([]string{"delete", "t1", "--purge-home"}, tc.args...)...)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("delete: %v, want %v", err, tc.wantErr)
			}

			asked := strings.Contains(stderr, "This deletes herdr-t1 AND its home volume, with all data in it. Continue? [y/N]")
			if asked == slices.Contains(tc.args, "--yes") {
				t.Errorf("stderr = %q; asked %v with args %v", stderr, asked, tc.args)
			}

			if tc.wantErr != nil {
				h.wantCalls(readEphemeral)

				if _, err := os.Stat(filepath.Join(h.dir, infra.VarsFile)); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("tfvars written after an abort: %v", err)
				}

				return
			}

			h.wantVars(`{"machines":{` + t2 + `},"retained_homes":{` + t3 + `}}`)
			h.wantCalls(readEphemeral, tc.wantApply)

			if strings.Contains(stderr, "Kept") {
				t.Errorf("stderr = %q: a purge keeps nothing", stderr)
			}
		})
	}
}

func TestDelete_Unknown(t *testing.T) {
	h := newHarness(t)

	if _, _, err := h.run("delete", "t9"); !errors.Is(err, herdr.ErrNotEphemeral) {
		t.Fatalf("delete: %v, want ErrNotEphemeral", err)
	}

	h.wantCalls(readEphemeral)
}

func TestHomeRm(t *testing.T) {
	h := newHarness(t)
	h.stdin = "yes\n"

	_, stderr, err := h.run("home", "rm", "t3")
	if err != nil {
		t.Fatalf("home rm: %v", err)
	}

	if !strings.Contains(stderr, "This deletes herdr-home-t3, with all data in it. Continue? [y/N]") {
		t.Errorf("stderr = %q", stderr)
	}

	h.wantVars(`{"machines":{` + t1 + `,` + t2 + `},"retained_homes":{}}`)
	h.wantCalls(readEphemeral, applyHardCall)
}

func TestHomeRm_Refused(t *testing.T) {
	h := newHarness(t)

	if _, _, err := h.run("home", "rm", "t1", "--yes"); !errors.Is(err, herdr.ErrNoRetainedHome) {
		t.Fatalf("home rm of an attached home: %v, want ErrNoRetainedHome", err)
	}

	h.stdin = "n\n"
	if _, _, err := h.run("home", "rm", "t3"); !errors.Is(err, errAborted) {
		t.Fatalf("home rm declined: %v, want errAborted", err)
	}

	if len(h.vars) != 0 {
		t.Errorf("applies = %d, want none", len(h.vars))
	}
}

func TestPower(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{args: []string{"stop", "ilyes"}, want: "upctl server stop 00-ilyes"},
		{args: []string{"start", "herdr-t2"}, want: "upctl server start 00-t2"},
	} {
		h := newHarness(t)

		if _, _, err := h.run(tc.args...); err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}

		h.wantCalls(readBoth, tc.want)

		if c := h.runner.Calls()[1]; !c.Interactive {
			t.Errorf("%v ran captured, want attached to the terminal", tc.args)
		}
	}
}

func TestPower_NoServer(t *testing.T) {
	h := newHarness(t)

	if _, _, err := h.run("stop", "t3"); !errors.Is(err, errNoServer) {
		t.Fatalf("stop of a machine without a server: %v, want errNoServer", err)
	}

	h.wantCalls(readBoth)
}
