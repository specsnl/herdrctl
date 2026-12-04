package herdr_test

import (
	"bytes"
	"testing"

	"github.com/specsnl/herdrctl/internal/herdr"
)

// The shape `tofu output -json` prints for the ephemeral stack.
const ephemeralOutputs = `{
  "config": {"sensitive": false, "type": ["object", {}], "value": {
    "machines": {"herdr-t1": {"owner": "ilyes", "home": "keep", "home_size_gb": 30}, "herdr-t2": {"owner": "anna"}},
    "retained_homes": {"herdr-t3": {"home_size_gb": 50}}}},
  "homes": {"sensitive": false, "value": {
    "herdr-t1": {"id": "01-home-t1", "size_gb": 30, "machine": "herdr-t1"},
    "herdr-t3": {"id": "01-home-t3", "size_gb": 50, "machine": null}}},
  "machines": {"sensitive": false, "value": {
    "herdr-t1": {"public_ip": "203.0.113.1", "vpn": "tailscale", "owner": "ilyes", "home_storage_id": "01-home-t1"},
    "herdr-t2": {"public_ip": "203.0.113.2", "vpn": "both", "owner": "anna", "home_storage_id": null}}},
  "servers": {"sensitive": false, "value": {"herdr-t1": "00-t1", "herdr-t2": "00-t2"}}
}`

const persistentOutputs = `{
  "homes": {"value": {"herdr-ilyes": {"id": "01-home-ilyes", "size_gb": 40, "machine": "herdr-ilyes"}}},
  "machines": {"value": {"herdr-ilyes": {"public_ip": "203.0.113.9", "vpn": "tailscale", "owner": "ilyes",
    "home_storage_id": "01-home-ilyes"}}},
  "servers": {"value": {"herdr-ilyes": "00-ilyes"}}
}`

func stacks(t *testing.T) []herdr.Stack {
	t.Helper()

	persistent, err := herdr.ParseOutputs([]byte(persistentOutputs))
	if err != nil {
		t.Fatalf("ParseOutputs(persistent): %v", err)
	}

	ephemeral, err := herdr.ParseOutputs([]byte(ephemeralOutputs))
	if err != nil {
		t.Fatalf("ParseOutputs(ephemeral): %v", err)
	}

	return []herdr.Stack{{Lifecycle: "persistent", Outputs: persistent}, {Lifecycle: "ephemeral", Outputs: ephemeral}}
}

func TestParseOutputs(t *testing.T) {
	s := stacks(t)

	if got := encode(t, s[0].Outputs.Config); got != `{"machines":{},"retained_homes":{}}` {
		t.Errorf("persistent config = %s, want empty", got)
	}

	eph := s[1].Outputs
	if !eph.Config.HasMachine("herdr-t2") || !eph.Config.HasRetainedHome("herdr-t3") {
		t.Errorf("ephemeral config = %s", encode(t, eph.Config))
	}

	if ip := eph.Machines["herdr-t1"].PublicIP; ip != "203.0.113.1" {
		t.Errorf("public ip = %q", ip)
	}

	never, err := herdr.ParseOutputs([]byte(`{}`))
	if err != nil || len(never.Servers) != 0 || never.Config.Machines == nil {
		t.Errorf("ParseOutputs({}) = %+v, %v; want empty outputs with an empty config", never, err)
	}

	if _, err := herdr.ParseOutputs([]byte(`not json`)); err == nil {
		t.Error("ParseOutputs(not json): want an error")
	}
}

func TestParseServers(t *testing.T) {
	servers, err := herdr.ParseServers([]byte(`{"servers":[{"uuid":"00-a","hostname":"herdr-t1","state":"started",` +
		`"plan":"CLOUDNATIVE-4xCPU-8GB","zone":"nl-ams1"},{"uuid":"00-b","hostname":"web-1","state":"stopped"}]}`))
	if err != nil {
		t.Fatalf("ParseServers: %v", err)
	}

	if got := herdr.ServerByHostname(servers, "herdr-t1"); len(got) != 1 || got[0] != "00-a" {
		t.Errorf("ServerByHostname(herdr-t1) = %v", got)
	}

	if got := herdr.ServerByHostname(servers, "herdr-t9"); got != nil {
		t.Errorf("ServerByHostname(herdr-t9) = %v, want none", got)
	}
}

func table(t *testing.T, header []string, rows [][]string) string {
	t.Helper()

	var buf bytes.Buffer
	if err := herdr.WriteTable(&buf, header, rows); err != nil {
		t.Fatalf("WriteTable: %v", err)
	}

	return buf.String()
}

func TestMachineRows(t *testing.T) {
	servers := []herdr.Server{
		{UUID: "00-ilyes", Hostname: "herdr-ilyes", State: "stopped", Plan: "CLOUDNATIVE-4xCPU-8GB"},
		{UUID: "00-t1", Hostname: "herdr-t1", State: "started", Plan: "CLOUDNATIVE-4xCPU-8GB"},
		// herdr-t2's server is gone from UpCloud, so it's left out, as the script did.
	}

	got := table(t, herdr.MachineHeader, herdr.MachineRows(stacks(t), servers))
	want := "" +
		"MACHINE      LIFECYCLE   STATE    PLAN                   PUBLIC IP    VPN        OWNER  HOME\n" +
		"herdr-ilyes  persistent  stopped  CLOUDNATIVE-4xCPU-8GB  203.0.113.9  tailscale  ilyes  home\n" +
		"herdr-t1     ephemeral   started  CLOUDNATIVE-4xCPU-8GB  203.0.113.1  tailscale  ilyes  home\n"

	if got != want {
		t.Errorf("table =\n%s\nwant\n%s", got, want)
	}
}

func TestMachineRows_MissingMachineOutput(t *testing.T) {
	s := []herdr.Stack{{Lifecycle: "ephemeral", Outputs: herdr.Outputs{Servers: map[string]string{"herdr-t1": "00-t1"}}}}

	rows := herdr.MachineRows(s, []herdr.Server{{UUID: "00-t1", State: "started", Plan: "P"}})
	if len(rows) != 1 || rows[0][4] != "-" || rows[0][6] != "-" || rows[0][7] != "-" {
		t.Errorf("rows = %v, want dashes for the missing values", rows)
	}
}

func TestHomeRows(t *testing.T) {
	got := table(t, herdr.HomeHeader, herdr.HomeRows(stacks(t)))
	want := "" +
		"HOME              LIFECYCLE   SIZE   MACHINE      STORAGE\n" +
		"herdr-home-ilyes  persistent  40 GB  herdr-ilyes  01-home-ilyes\n" +
		"herdr-home-t1     ephemeral   30 GB  herdr-t1     01-home-t1\n" +
		"herdr-home-t3     ephemeral   50 GB  retained     01-home-t3\n"

	if got != want {
		t.Errorf("table =\n%s\nwant\n%s", got, want)
	}
}

func TestHomeRows_None(t *testing.T) {
	if got := table(t, herdr.HomeHeader, herdr.HomeRows(nil)); got != "HOME  LIFECYCLE  SIZE  MACHINE  STORAGE\n" {
		t.Errorf("table = %q, want only the header", got)
	}
}

func TestServerUUID(t *testing.T) {
	s := stacks(t)

	for hostname, want := range map[string]string{"herdr-ilyes": "00-ilyes", "herdr-t2": "00-t2", "herdr-t3": ""} {
		got, ok := herdr.ServerUUID(s, hostname)
		if got != want || ok != (want != "") {
			t.Errorf("ServerUUID(%s) = %q, %v; want %q", hostname, got, ok, want)
		}
	}
}
