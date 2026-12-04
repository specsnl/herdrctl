package herdr_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/specsnl/herdrctl/internal/herdr"
)

func TestHostname(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		wantErr    bool
	}{
		{name: "t1", want: "herdr-t1"},
		{name: "herdr-t1", want: "herdr-t1"},
		{name: "herdr-herdr-t1", want: "herdr-herdr-t1"},
		{name: "a-1", want: "herdr-a-1"},
		{name: strings.Repeat("a", 57), want: "herdr-" + strings.Repeat("a", 57)},
		{name: strings.Repeat("a", 58), wantErr: true},
		{name: "", wantErr: true},
		{name: "herdr-", wantErr: true},
		{name: "T1", wantErr: true},
		{name: "t_1", wantErr: true},
		{name: "-t1", wantErr: true},
		{name: "t1-", wantErr: true},
		{name: "t1;rm", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := herdr.Hostname(tc.name)
			if tc.wantErr {
				if !errors.Is(err, herdr.ErrInvalidName) {
					t.Fatalf("Hostname(%q) = %q, %v; want ErrInvalidName", tc.name, got, err)
				}

				return
			}

			if err != nil || got != tc.want {
				t.Fatalf("Hostname(%q) = %q, %v; want %q", tc.name, got, err, tc.want)
			}
		})
	}
}

func TestHomeTitle(t *testing.T) {
	if got := herdr.HomeTitle("herdr-t1"); got != "herdr-home-t1" {
		t.Errorf("HomeTitle = %q, want herdr-home-t1", got)
	}
}

// config parses a config output value; machines keep the attributes tofu prints for them.
func config(t *testing.T, value string) herdr.Config {
	t.Helper()

	c, err := herdr.ParseConfig(json.RawMessage(value))
	if err != nil {
		t.Fatalf("ParseConfig: %v", err)
	}

	return c
}

func encode(t *testing.T, c herdr.Config) string {
	t.Helper()

	data, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	return string(data)
}

// What tofu prints for a machine that was added with only an owner.
const t2 = `{"disk_size":null,"down":false,"home":"none","home_size_gb":30,"owner":"anna",` +
	`"plan":"CLOUDNATIVE-4xCPU-8GB","vpn":"tailscale","future":"kept"}`

func TestParseConfig_Empty(t *testing.T) {
	for _, value := range []string{"", "null", "{}"} {
		got := encode(t, config(t, value))
		if want := `{"machines":{},"retained_homes":{}}`; got != want {
			t.Errorf("ParseConfig(%q) = %s, want %s", value, got, want)
		}
	}
}

func TestUp(t *testing.T) {
	base := `{"machines":{"herdr-t2":` + t2 + `},"retained_homes":{"herdr-t3":{"home_size_gb":50}}}`

	for _, tc := range []struct {
		name     string
		hostname string
		spec     herdr.MachineSpec
		want     herdr.UpResult
		machine  string
		retained string
	}{
		{
			name:     "only the owner, so the stack's defaults apply",
			hostname: "herdr-t1",
			spec:     herdr.MachineSpec{Owner: "ilyes"},
			want:     herdr.Added,
			machine:  `{"owner":"ilyes"}`,
			retained: `{"herdr-t3":{"home_size_gb":50}}`,
		},
		{
			name:     "every option",
			hostname: "herdr-t1",
			spec: herdr.MachineSpec{
				Owner: "ilyes", KeepHome: true, VPN: "both", Plan: "CLOUDNATIVE-8xCPU-16GB", DiskGB: 20, HomeSizeGB: 60,
			},
			want: herdr.Added,
			machine: `{"disk_size":20,"home":"keep","home_size_gb":60,"owner":"ilyes",` +
				`"plan":"CLOUDNATIVE-8xCPU-16GB","vpn":"both"}`,
			retained: `{"herdr-t3":{"home_size_gb":50}}`,
		},
		{
			name:     "a home size without a kept home is passed on, like the script",
			hostname: "herdr-t1",
			spec:     herdr.MachineSpec{Owner: "ilyes", HomeSizeGB: 60},
			want:     herdr.Added,
			machine:  `{"home_size_gb":60,"owner":"ilyes"}`,
			retained: `{"herdr-t3":{"home_size_gb":50}}`,
		},
		{
			name:     "a retained home comes back with its own size",
			hostname: "herdr-t3",
			spec:     herdr.MachineSpec{Owner: "ilyes", HomeSizeGB: 99, VPN: "netbird"},
			want:     herdr.AddedWithRetainedHome,
			machine:  `{"home":"keep","home_size_gb":50,"owner":"ilyes","vpn":"netbird"}`,
			retained: `{}`,
		},
		{
			name:     "an existing machine stays as it is, without an owner",
			hostname: "herdr-t2",
			spec:     herdr.MachineSpec{Plan: "ignored"},
			want:     herdr.Unchanged,
			machine:  t2,
			retained: `{"herdr-t3":{"home_size_gb":50}}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := config(t, base)

			got, err := c.Up(tc.hostname, tc.spec)
			if err != nil || got != tc.want {
				t.Fatalf("Up = %v, %v; want %v", got, err, tc.want)
			}

			if m := string(c.Machines[tc.hostname]); m != tc.machine {
				t.Errorf("machine = %s\nwant      %s", m, tc.machine)
			}

			if m := string(c.Machines["herdr-t2"]); m != t2 {
				t.Errorf("the other machine changed: %s", m)
			}

			retained, _ := json.Marshal(c.RetainedHomes)
			if string(retained) != tc.retained {
				t.Errorf("retained_homes = %s, want %s", retained, tc.retained)
			}
		})
	}
}

func TestUp_NeedsOwner(t *testing.T) {
	c := config(t, `{}`)

	if _, err := c.Up("herdr-t1", herdr.MachineSpec{}); !errors.Is(err, herdr.ErrOwnerRequired) {
		t.Fatalf("Up without owner: %v, want ErrOwnerRequired", err)
	}

	if len(c.Machines) != 0 {
		t.Errorf("machines = %v, want none", c.Machines)
	}
}

func TestDelete(t *testing.T) {
	base := `{"machines":{` +
		`"herdr-t1":{"owner":"ilyes","home":"keep","home_size_gb":40},` +
		`"herdr-t2":` + t2 + `,` +
		`"herdr-t4":{"owner":"ilyes","home":"keep","home_size_gb":null}` +
		`},"retained_homes":{"herdr-t3":{"home_size_gb":50}}}`

	for _, tc := range []struct {
		name     string
		hostname string
		purge    bool
		kept     bool
		want     string
	}{
		{
			name:     "a kept home moves to retained_homes",
			hostname: "herdr-t1",
			kept:     true,
			want: `{"machines":{"herdr-t2":` + t2 + `,"herdr-t4":{"owner":"ilyes","home":"keep","home_size_gb":null}},` +
				`"retained_homes":{"herdr-t1":{"home_size_gb":40},"herdr-t3":{"home_size_gb":50}}}`,
		},
		{
			name:     "a kept home without a size gets the stack's default",
			hostname: "herdr-t4",
			kept:     true,
			want: `{"machines":{"herdr-t1":{"owner":"ilyes","home":"keep","home_size_gb":40},"herdr-t2":` + t2 + `},` +
				`"retained_homes":{"herdr-t3":{"home_size_gb":50},"herdr-t4":{"home_size_gb":30}}}`,
		},
		{
			name:     "a machine without a home goes",
			hostname: "herdr-t2",
			want: `{"machines":{"herdr-t1":{"owner":"ilyes","home":"keep","home_size_gb":40},` +
				`"herdr-t4":{"owner":"ilyes","home":"keep","home_size_gb":null}},` +
				`"retained_homes":{"herdr-t3":{"home_size_gb":50}}}`,
		},
		{
			name:     "purge drops the home too",
			hostname: "herdr-t1",
			purge:    true,
			want: `{"machines":{"herdr-t2":` + t2 + `,"herdr-t4":{"owner":"ilyes","home":"keep","home_size_gb":null}},` +
				`"retained_homes":{"herdr-t3":{"home_size_gb":50}}}`,
		},
		{
			name:     "purge drops a home that was retained before",
			hostname: "herdr-t3",
			purge:    true,
			want: `{"machines":{"herdr-t1":{"owner":"ilyes","home":"keep","home_size_gb":40},"herdr-t2":` + t2 +
				`,"herdr-t4":{"owner":"ilyes","home":"keep","home_size_gb":null}},"retained_homes":{}}`,
		},
		{
			name:     "a retained home stays without purge",
			hostname: "herdr-t3",
			kept:     true,
			want:     base,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := config(t, base)

			kept, err := c.Delete(tc.hostname, tc.purge)
			if err != nil || kept != tc.kept {
				t.Fatalf("Delete = %v, %v; want %v", kept, err, tc.kept)
			}

			if got := encode(t, c); got != encode(t, config(t, tc.want)) {
				t.Errorf("config = %s\nwant     %s", got, encode(t, config(t, tc.want)))
			}
		})
	}
}

func TestDelete_Unknown(t *testing.T) {
	c := config(t, `{"machines":{"herdr-t1":{"owner":"ilyes"}}}`)

	if _, err := c.Delete("herdr-t9", false); !errors.Is(err, herdr.ErrNotEphemeral) {
		t.Fatalf("Delete: %v, want ErrNotEphemeral", err)
	}
}

func TestRemoveHome(t *testing.T) {
	c := config(t, `{"machines":{"herdr-t1":{"owner":"ilyes","home":"keep"}},"retained_homes":{"herdr-t3":{"home_size_gb":50}}}`)

	if err := c.RemoveHome("herdr-t1"); !errors.Is(err, herdr.ErrNoRetainedHome) {
		t.Fatalf("RemoveHome of a machine's attached home: %v, want ErrNoRetainedHome", err)
	}

	if err := c.RemoveHome("herdr-t3"); err != nil {
		t.Fatalf("RemoveHome: %v", err)
	}

	if got, want := encode(t, c), `{"machines":{"herdr-t1":{"owner":"ilyes","home":"keep"}},"retained_homes":{}}`; got != want {
		t.Errorf("config = %s, want %s", got, want)
	}
}
