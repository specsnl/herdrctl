package infra

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Ansible is the Ansible checkout that configures the herdr machines.
type Ansible struct {
	Dir    string
	Runner Runner
}

// Playbook runs the herdr playbook for one machine, through the checkout's Task.
func (a Ansible) Playbook(ctx context.Context, hostname string) error {
	err := a.Runner.Run(ctx, Command{
		Name: "task",
		Args: []string{"-d", a.Dir, "playbook:herdr", "--", "--limit", hostname},
	})
	if err != nil {
		return fmt.Errorf("playbook for %s: %w", hostname, err)
	}

	return nil
}

// KnownHosts is the checkout's known_hosts file, which Ansible fills on first use.
func (a Ansible) KnownHosts() string {
	return filepath.Join(a.Dir, "known_hosts")
}

// ForgetHost removes ip's host key from KnownHosts. UpCloud hands the address to a later server, whose new key
// would otherwise stop the playbook. It reports false when there is no known_hosts file.
func (a Ansible) ForgetHost(ctx context.Context, ip string) (bool, error) {
	file := a.KnownHosts()
	if _, err := os.Stat(file); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if _, err := a.Runner.Output(ctx, Command{Name: "ssh-keygen", Args: []string{"-f", file, "-R", ip}, Quiet: true}); err != nil {
		return false, fmt.Errorf("remove %s from %s: %w", ip, file, err)
	}

	// ssh-keygen keeps the old file as known_hosts.old, which nothing ignores in the checkout.
	if err := os.Remove(file + ".old"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return true, fmt.Errorf("remove %s.old: %w", file, err)
	}

	return true, nil
}
