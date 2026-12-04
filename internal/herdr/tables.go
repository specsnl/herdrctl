package herdr

import (
	"fmt"
	"io"
	"slices"
	"text/tabwriter"
)

// Stack is a herdr stack's outputs, with its lifecycle (persistent or ephemeral) for the tables.
type Stack struct {
	Lifecycle string
	Outputs   Outputs
}

// MachineHeader is the header of MachineRows.
var MachineHeader = []string{"MACHINE", "LIFECYCLE", "STATE", "PLAN", "PUBLIC IP", "VPN", "OWNER", "HOME"}

// MachineRows lists the machines of the stacks that have a server, in stack order and by name, with the power
// state and plan of their live server. A machine whose server isn't in servers is left out.
func MachineRows(stacks []Stack, servers []Server) [][]string {
	live := make(map[string]Server, len(servers))
	for _, s := range servers {
		live[s.UUID] = s
	}

	var rows [][]string

	for _, stack := range stacks {
		for _, name := range sortedKeys(stack.Outputs.Servers) {
			server, ok := live[stack.Outputs.Servers[name]]
			if !ok {
				continue
			}

			machine := stack.Outputs.Machines[name]

			home := "-"
			if machine.HomeStorageID != nil && *machine.HomeStorageID != "" {
				home = "home"
			}

			rows = append(rows, []string{
				name, stack.Lifecycle, server.State, server.Plan,
				orDash(machine.PublicIP), orDash(machine.VPN), orDash(machine.Owner), home,
			})
		}
	}

	return rows
}

// HomeHeader is the header of HomeRows.
var HomeHeader = []string{"HOME", "LIFECYCLE", "SIZE", "MACHINE", "STORAGE"}

// HomeRows lists the home volumes of the stacks, attached and retained, in stack order and by machine name.
func HomeRows(stacks []Stack) [][]string {
	var rows [][]string

	for _, stack := range stacks {
		for _, name := range sortedKeys(stack.Outputs.Homes) {
			home := stack.Outputs.Homes[name]

			machine := "retained"
			if home.Machine != nil {
				machine = *home.Machine
			}

			rows = append(rows, []string{
				HomeTitle(name), stack.Lifecycle, fmt.Sprintf("%d GB", home.SizeGB), machine, home.ID,
			})
		}
	}

	return rows
}

// ServerUUID returns the server UUID of hostname from the first stack that has it up.
func ServerUUID(stacks []Stack, hostname string) (string, bool) {
	for _, stack := range stacks {
		if uuid, ok := stack.Outputs.Servers[hostname]; ok && uuid != "" {
			return uuid, true
		}
	}

	return "", false
}

// WriteTable writes header and rows as columns aligned with two spaces between them.
func WriteTable(w io.Writer, header []string, rows [][]string) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)

	for _, row := range append([][]string{header}, rows...) {
		for i, cell := range row {
			if i > 0 {
				fmt.Fprint(tw, "\t")
			}

			fmt.Fprint(tw, cell)
		}

		fmt.Fprintln(tw)
	}

	if err := tw.Flush(); err != nil {
		return fmt.Errorf("write the table: %w", err)
	}

	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}

	return s
}
