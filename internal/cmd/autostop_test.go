package cmd

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/specsnl/herdr-autostop/status"
)

// Status lines byte for byte as herdr-autostop v0.1.0 prints them. now is 2026-12-04 16:00 UTC.
const (
	statusIdle = `{"version":1,"mode":"idle","hours":2,"activity":null,"deadline":1796407200,` +
		`"snoozed_until":null,"warned_at":null,"now":1796400000}` + "\n"
	statusIdleActive = `{"version":1,"mode":"idle","hours":1,"activity":"ssh session (pts/0)","deadline":null,` +
		`"snoozed_until":null,"warned_at":null,"now":1796400000}` + "\n"
	statusAfterWarned = `{"version":1,"mode":"after","hours":8,"activity":null,"deadline":1796401800,` +
		`"snoozed_until":1796401800,"warned_at":1796399100,"now":1796400000,"later_field":true}` + "\n"
	statusOff = `{"version":1,"mode":"off","hours":null,"activity":null,"deadline":null,` +
		`"snoozed_until":null,"warned_at":null,"now":1796400000}` + "\n"
	statusV2 = `{"version":2,"mode":"off","now":1796400000}` + "\n"
)

const statusCall = "ssh code@herdr-t1 herdr-autostop status --json"

func TestAutostop_Show(t *testing.T) {
	for _, tc := range []struct {
		name, status, want string
	}{
		{
			name:   "idle",
			status: statusIdle,
			want: "herdr-t1: powers off after 2 idle hours\n" +
				"  powers off:    2026-12-04 18:00 UTC (in 2h)\n",
		},
		{
			name:   "idle, held up by activity",
			status: statusIdleActive,
			want: "herdr-t1: powers off after 1 idle hour\n" +
				"  kept up by:    ssh session (pts/0)\n",
		},
		{
			name:   "after, warned and snoozed, with a field from a later release",
			status: statusAfterWarned,
			want: "herdr-t1: powers off 8 hours after boot\n" +
				"  powers off:    2026-12-04 16:30 UTC (in 30m)\n" +
				"  snoozed until: 2026-12-04 16:30 UTC (in 30m)\n" +
				"  warned at:     2026-12-04 15:45 UTC\n",
		},
		{
			name:   "off",
			status: statusOff,
			want:   "herdr-t1: autostop is off\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.status = tc.status

			stdout, stderr, err := h.run("autostop", "t1")
			if err != nil {
				t.Fatalf("autostop: %v", err)
			}

			if stdout != tc.want || stderr != "" {
				t.Errorf("stdout =\n%s\nwant\n%s\nstderr = %q", stdout, tc.want, stderr)
			}

			h.wantCalls(statusCall)
		})
	}
}

func TestAutostop_JSONIsTheContract(t *testing.T) {
	for _, st := range []string{statusIdle, statusAfterWarned} {
		h := newHarness(t)
		h.status = st

		stdout, _, err := h.run("autostop", "t1", "--json")
		if err != nil {
			t.Fatalf("autostop --json: %v", err)
		}

		if stdout != st {
			t.Errorf("stdout = %q, want the status bytes %q", stdout, st)
		}
	}
}

func TestAutostop_Set(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{args: []string{"--idle", "2h"}, want: "ssh code@herdr-t1 sudo -n herdr-autostop enable --idle 2h"},
		{args: []string{"--idle", "3"}, want: "ssh code@herdr-t1 sudo -n herdr-autostop enable --idle 3h"},
		{args: []string{"--after", "168h"}, want: "ssh code@herdr-t1 sudo -n herdr-autostop enable --after 168h"},
		{args: []string{"--off"}, want: "ssh code@herdr-t1 sudo -n herdr-autostop disable"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			h := newHarness(t)
			h.status = statusOff

			if _, _, err := h.run(append([]string{"autostop", "t1"}, tc.args...)...); err != nil {
				t.Fatalf("autostop: %v", err)
			}

			h.wantCalls(tc.want, statusCall)

			if calls := h.runner.Calls(); !calls[0].Interactive || calls[1].Interactive {
				t.Errorf("the change must run attached to the terminal and the status captured: %+v", calls)
			}
		})
	}
}

func TestAutostop_SSHHost(t *testing.T) {
	h := newHarness(t)
	h.status = statusOff

	if _, _, err := h.run("autostop", "herdr-t1", "--off", "--ssh-host", "203.0.113.1"); err != nil {
		t.Fatalf("autostop: %v", err)
	}

	h.wantCalls("ssh code@203.0.113.1 sudo -n herdr-autostop disable", "ssh code@203.0.113.1 herdr-autostop status --json")
}

func TestAutostop_Refused(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want error
	}{
		{name: "zero hours", args: []string{"--idle", "0h"}, want: errHours},
		{name: "too many hours", args: []string{"--after", "169"}, want: errHours},
		{name: "not a number", args: []string{"--idle", "two"}, want: errHours},
		{name: "two modes", args: []string{"--idle", "2h", "--off"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)

			_, _, err := h.run(append([]string{"autostop", "t1"}, tc.args...)...)
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("autostop: %v, want %v", err, tc.want)
			}

			h.wantCalls()
		})
	}
}

func TestAutostop_OtherContractVersion(t *testing.T) {
	h := newHarness(t)
	h.status = statusV2

	if _, _, err := h.run("autostop", "t1"); !errors.Is(err, status.ErrVersion) {
		t.Fatalf("autostop: %v, want status.ErrVersion", err)
	}
}

func TestAutostop_NoStatus(t *testing.T) {
	h := newHarness(t)
	h.status = "herdr-autostop: command not found\n"

	if _, _, err := h.run("autostop", "t1"); err == nil {
		t.Fatal("want an error for output that isn't a status")
	}
}

func TestHoursMinutes(t *testing.T) {
	for d, want := range map[time.Duration]string{
		2 * time.Hour:                 "2h",
		30 * time.Minute:              "30m",
		time.Hour + 52*time.Minute:    "1h52m",
		168*time.Hour + 5*time.Minute: "168h5m",
	} {
		if got := hoursMinutes(d); got != want {
			t.Errorf("hoursMinutes(%v) = %q, want %q", d, got, want)
		}
	}
}
