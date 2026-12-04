package herdr

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

var (
	// ErrOwnerRequired is returned when a new machine has no owner.
	ErrOwnerRequired = errors.New("a new machine needs an owner: pass --owner or set HERDR_OWNER")
	// ErrNotEphemeral is returned for a name that is neither a machine nor a retained home of the ephemeral
	// stack.
	ErrNotEphemeral = errors.New("not an ephemeral herdr machine")
	// ErrNoRetainedHome is returned for a name without a retained home.
	ErrNoRetainedHome = errors.New("no retained home")
)

// The stack's default for home_size_gb, for a machine whose config has none.
const defaultHomeSizeGB = "30"

// Config is the machines and retained homes of the ephemeral stack: its config output, and the tfvars file
// written from it before every change.
//
// The entries stay raw JSON, so an attribute herdrctl doesn't know survives a change to another machine
// unchanged, instead of falling back to the stack's default.
type Config struct {
	Machines      map[string]json.RawMessage `json:"machines"`
	RetainedHomes map[string]json.RawMessage `json:"retained_homes"`
}

// MachineSpec is what `up` was given for a new machine. Zero values are left out of the config, so the stack's
// defaults apply.
type MachineSpec struct {
	Owner      string
	KeepHome   bool
	VPN        string
	Plan       string
	DiskGB     int
	HomeSizeGB int
}

// UpResult says what Up changed.
type UpResult int

const (
	// Unchanged: the machine exists already and is applied again as it is.
	Unchanged UpResult = iota
	// Added: a new machine.
	Added
	// AddedWithRetainedHome: a new machine that gets the retained home of its name back.
	AddedWithRetainedHome
)

type machineEntry struct {
	Home       *string         `json:"home"`
	HomeSizeGB json.RawMessage `json:"home_size_gb"`
}

// ParseConfig reads the config output's value. A stack that was never applied has none: that is an empty
// config, not an error.
func ParseConfig(value json.RawMessage) (Config, error) {
	var c Config
	if len(value) > 0 && !bytes.Equal(value, []byte("null")) {
		if err := json.Unmarshal(value, &c); err != nil {
			return Config{}, fmt.Errorf("parse the config output: %w", err)
		}
	}

	if c.Machines == nil {
		c.Machines = map[string]json.RawMessage{}
	}

	if c.RetainedHomes == nil {
		c.RetainedHomes = map[string]json.RawMessage{}
	}

	return c, nil
}

// HasMachine reports whether hostname is a machine of the stack.
func (c Config) HasMachine(hostname string) bool {
	_, ok := c.Machines[hostname]

	return ok
}

// HasRetainedHome reports whether hostname has a retained home.
func (c Config) HasRetainedHome(hostname string) bool {
	_, ok := c.RetainedHomes[hostname]

	return ok
}

// Up adds hostname as a new machine, unless it exists already. A retained home of that name comes back, with
// its size, whatever spec says about the home.
func (c Config) Up(hostname string, spec MachineSpec) (UpResult, error) {
	if c.HasMachine(hostname) {
		return Unchanged, nil
	}

	if spec.Owner == "" {
		return Unchanged, ErrOwnerRequired
	}

	machine := map[string]any{"owner": spec.Owner}

	kept, retained := c.RetainedHomes[hostname]
	if retained {
		var home struct {
			HomeSizeGB json.RawMessage `json:"home_size_gb"`
		}
		if err := json.Unmarshal(kept, &home); err != nil {
			return Unchanged, fmt.Errorf("parse the retained home of %s: %w", hostname, err)
		}

		machine["home"] = "keep"
		machine["home_size_gb"] = home.HomeSizeGB
	} else {
		if spec.KeepHome {
			machine["home"] = "keep"
		}

		if spec.HomeSizeGB > 0 {
			machine["home_size_gb"] = spec.HomeSizeGB
		}
	}

	if spec.VPN != "" {
		machine["vpn"] = spec.VPN
	}

	if spec.Plan != "" {
		machine["plan"] = spec.Plan
	}

	if spec.DiskGB > 0 {
		machine["disk_size"] = spec.DiskGB
	}

	raw, err := json.Marshal(machine)
	if err != nil {
		return Unchanged, fmt.Errorf("encode %s: %w", hostname, err)
	}

	c.Machines[hostname] = raw
	delete(c.RetainedHomes, hostname)

	if retained {
		return AddedWithRetainedHome, nil
	}

	return Added, nil
}

// Delete removes hostname. A machine with a kept home leaves it in retained_homes, detached, unless purge is
// set, which also drops a home that was retained before. It reports whether a home is retained afterwards.
func (c Config) Delete(hostname string, purge bool) (bool, error) {
	if !c.HasMachine(hostname) && !c.HasRetainedHome(hostname) {
		return false, fmt.Errorf("%s: %w", hostname, ErrNotEphemeral)
	}

	if purge {
		delete(c.Machines, hostname)
		delete(c.RetainedHomes, hostname)

		return false, nil
	}

	if raw, ok := c.Machines[hostname]; ok {
		var machine machineEntry
		if err := json.Unmarshal(raw, &machine); err != nil {
			return false, fmt.Errorf("parse %s: %w", hostname, err)
		}

		if machine.Home != nil && *machine.Home == "keep" {
			size := machine.HomeSizeGB
			if len(size) == 0 || bytes.Equal(size, []byte("null")) {
				size = json.RawMessage(defaultHomeSizeGB)
			}

			home, err := json.Marshal(map[string]json.RawMessage{"home_size_gb": size})
			if err != nil {
				return false, fmt.Errorf("encode the home of %s: %w", hostname, err)
			}

			c.RetainedHomes[hostname] = home
		}

		delete(c.Machines, hostname)
	}

	return c.HasRetainedHome(hostname), nil
}

// RemoveHome drops the retained home of hostname, which the apply then deletes.
func (c Config) RemoveHome(hostname string) error {
	if !c.HasRetainedHome(hostname) {
		return fmt.Errorf("%s: %w", hostname, ErrNoRetainedHome)
	}

	delete(c.RetainedHomes, hostname)

	return nil
}
