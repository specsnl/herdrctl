package cmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/specsnl/herdrctl/internal/infra"
	"github.com/specsnl/herdrctl/internal/infra/infratest"
)

const (
	persistentOutputs = `{
  "homes": {"value": {"herdr-ilyes": {"id": "01-home-ilyes", "size_gb": 40, "machine": "herdr-ilyes"}}},
  "machines": {"value": {"herdr-ilyes": {"public_ip": "203.0.113.9", "vpn": "tailscale", "owner": "ilyes",
    "home_storage_id": "01-home-ilyes"}}},
  "servers": {"value": {"herdr-ilyes": "00-ilyes"}}
}`

	ephemeralOutputs = `{
  "config": {"value": {
    "machines": {
      "herdr-t1": {"owner": "ilyes", "home": "keep", "home_size_gb": 40, "plan": "CLOUDNATIVE-4xCPU-8GB"},
      "herdr-t2": {"owner": "anna", "home": "none"}},
    "retained_homes": {"herdr-t3": {"home_size_gb": 50}}}},
  "homes": {"value": {
    "herdr-t1": {"id": "01-home-t1", "size_gb": 40, "machine": "herdr-t1"},
    "herdr-t3": {"id": "01-home-t3", "size_gb": 50, "machine": null}}},
  "machines": {"value": {
    "herdr-t1": {"public_ip": "203.0.113.1", "vpn": "tailscale", "owner": "ilyes", "home_storage_id": "01-home-t1"},
    "herdr-t2": {"public_ip": "203.0.113.2", "vpn": "both", "owner": "anna", "home_storage_id": null}}},
  "servers": {"value": {"herdr-t1": "00-t1", "herdr-t2": "00-t2"}}
}`

	// herdr-web is a server outside the herdr stacks.
	serverList = `{"servers": [
  {"uuid": "00-ilyes", "hostname": "herdr-ilyes", "state": "stopped", "plan": "CLOUDNATIVE-4xCPU-8GB"},
  {"uuid": "00-t1", "hostname": "herdr-t1", "state": "started", "plan": "CLOUDNATIVE-4xCPU-8GB"},
  {"uuid": "00-t2", "hostname": "herdr-t2", "state": "started", "plan": "CLOUDNATIVE-8xCPU-16GB"},
  {"uuid": "00-web", "hostname": "herdr-web", "state": "started", "plan": "1xCPU-1GB"}]}`

	tailscaleKey = "tskey-api-good"
)

// harness runs herdrctl against a fake OpenTofu checkout, a fake runner and a fake Tailscale API.
type harness struct {
	t *testing.T

	dir     string
	ansible string
	env     map[string]string
	stdin   string

	runner *infratest.Runner

	// applyErr is what an apply returns; vars holds the tfvars file as each apply saw it.
	applyErr error
	vars     []string

	// status is what `herdr-autostop status --json` prints over the fake ssh.
	status string

	mu       sync.Mutex
	tailnet  *httptest.Server
	tsDelete []string
}

func newHarness(t *testing.T) *harness {
	t.Helper()

	h := &harness{t: t, dir: t.TempDir(), ansible: t.TempDir(), env: map[string]string{}}

	if err := os.MkdirAll(filepath.Join(h.dir, infra.EphemeralStack), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(h.dir, "op.env"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	h.runner = &infratest.Runner{Handle: h.handle}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /tailnet/-/devices", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+tailscaleKey {
			http.Error(w, "unauthorized", http.StatusUnauthorized)

			return
		}

		_, _ = w.Write([]byte(`{"devices": [{"id": "n1", "hostname": "herdr-t1", "tags": ["tag:herdr"]}]}`))
	})
	mux.HandleFunc("DELETE /device/{id}", func(_ http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()

		h.tsDelete = append(h.tsDelete, r.PathValue("id"))
	})

	h.tailnet = httptest.NewServer(mux)
	t.Cleanup(h.tailnet.Close)

	return h
}

func (h *harness) handle(c infratest.Call) ([]byte, error) {
	inner := c.Inner()

	switch {
	case infratest.IsRead(c):
		servers := ""
		if inner[4] == "true" {
			servers = serverList
		}

		stacks := map[string]string{}
		for _, stack := range inner[5:] {
			stacks[stack] = map[string]string{
				infra.PersistentStack: persistentOutputs,
				infra.EphemeralStack:  ephemeralOutputs,
			}[stack]
		}

		return infratest.ReadOutput(servers, stacks), nil
	case inner[0] == "terramate":
		data, err := os.ReadFile(filepath.Join(h.dir, infra.VarsFile))
		if err != nil {
			h.t.Errorf("apply without a tfvars file: %v", err)
		}

		h.vars = append(h.vars, string(data))

		return nil, h.applyErr
	case inner[0] == "ssh" && slices.Contains(inner, "--json"):
		return []byte(h.status), nil
	case slices.Contains(inner, "printenv"):
		return []byte(tailscaleKey + "\n"), nil
	}

	return nil, nil
}

func (h *harness) run(args ...string) (string, string, error) {
	h.t.Helper()

	var stdout, stderr bytes.Buffer

	root := newRootCmd(deps{
		runner:       h.runner,
		getenv:       func(name string) string { return h.env[name] },
		tailscaleURL: h.tailnet.URL,
		httpClient:   h.tailnet.Client(),
		location:     time.UTC,
	})
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetIn(strings.NewReader(h.stdin))
	root.SetArgs(append([]string{"--dir", h.dir}, args...))

	err := root.Execute()

	return stdout.String(), stderr.String(), err
}

// calls describes the recorded calls: "read <servers> <stacks...>" for a read, else the inner command.
func (h *harness) calls() []string {
	var out []string

	for _, c := range h.runner.Calls() {
		inner := c.Inner()
		if infratest.IsRead(c) {
			out = append(out, strings.Join(append([]string{"read", inner[4]}, inner[5:]...), " "))

			continue
		}

		out = append(out, strings.Join(inner, " "))
	}

	return out
}

func (h *harness) wantCalls(want ...string) {
	h.t.Helper()

	if got := h.calls(); !slices.Equal(got, want) {
		h.t.Errorf("calls =\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

const (
	readEphemeral        = "read false " + infra.EphemeralStack
	readEphemeralServers = "read true " + infra.EphemeralStack
	readBoth             = "read false " + infra.PersistentStack + " " + infra.EphemeralStack
	applyCmd             = "terramate run --chdir " + infra.EphemeralStack + " --disable-safeguards=git-out-of-sync -- env "
	applyCall            = applyCmd + "TF_VAR_hard_delete=false tofu apply -input=true"
	applyHardCall        = applyCmd + "TF_VAR_hard_delete=true tofu apply -input=true"
)
