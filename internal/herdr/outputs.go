package herdr

import (
	"encoding/json"
	"fmt"
)

// Outputs are the outputs of a herdr stack. The persistent stack has no config.
type Outputs struct {
	Config   Config
	Machines map[string]MachineInfo
	Homes    map[string]Home
	// Servers is the server UUID per machine that is up.
	Servers map[string]string
}

// MachineInfo is a machine that is up, from the machines output.
type MachineInfo struct {
	PublicIP      string  `json:"public_ip"`
	VPN           string  `json:"vpn"`
	Owner         string  `json:"owner"`
	HomeStorageID *string `json:"home_storage_id"`
}

// Home is a home volume, from the homes output. Machine is nil while the volume is retained.
type Home struct {
	ID      string  `json:"id"`
	SizeGB  int     `json:"size_gb"`
	Machine *string `json:"machine"`
}

// Server is a server as `upctl server list -o json` lists it.
type Server struct {
	UUID     string `json:"uuid"`
	Hostname string `json:"hostname"`
	State    string `json:"state"`
	Plan     string `json:"plan"`
}

// ParseOutputs reads `tofu output -json`. A stack that was never applied prints {}, which gives empty
// outputs.
func ParseOutputs(data []byte) (Outputs, error) {
	var raw map[string]struct {
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Outputs{}, fmt.Errorf("parse the stack outputs: %w", err)
	}

	config, err := ParseConfig(raw["config"].Value)
	if err != nil {
		return Outputs{}, err
	}

	out := Outputs{Config: config}

	for name, target := range map[string]any{
		"machines": &out.Machines,
		"homes":    &out.Homes,
		"servers":  &out.Servers,
	} {
		if value := raw[name].Value; len(value) > 0 {
			if err := json.Unmarshal(value, target); err != nil {
				return Outputs{}, fmt.Errorf("parse the %s output: %w", name, err)
			}
		}
	}

	return out, nil
}

// ParseServers reads `upctl server list -o json`.
func ParseServers(data []byte) ([]Server, error) {
	var list struct {
		Servers []Server `json:"servers"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("parse the server list: %w", err)
	}

	return list.Servers, nil
}

// ServerByHostname returns the UUIDs of the servers named hostname, in any stack or none.
func ServerByHostname(servers []Server, hostname string) []string {
	var uuids []string

	for _, s := range servers {
		if s.Hostname == hostname {
			uuids = append(uuids, s.UUID)
		}
	}

	return uuids
}
