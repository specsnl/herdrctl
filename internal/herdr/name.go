// Package herdr holds what herdrctl knows about herdr machines without running anything: their names,
// the ephemeral stack's config and how a change edits it, and the stack outputs it lists.
package herdr

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const prefix = "herdr-"

// ErrInvalidName is returned for a NAME that can't be part of a hostname.
var ErrInvalidName = errors.New("invalid machine name")

// A hostname is at most 63 characters, so the part after "herdr-" at most 57.
var validShort = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,55}[a-z0-9])?$`)

// Hostname turns a NAME as the tasks take it, t1 or herdr-t1, into the machine's hostname, herdr-t1. The
// hostname is also its name in the tailnet, the inventory and the stack.
func Hostname(name string) (string, error) {
	short := strings.TrimPrefix(name, prefix)
	if !validShort.MatchString(short) {
		return "", fmt.Errorf("%w: %q: use lowercase letters, digits and dashes, e.g. t1", ErrInvalidName, name)
	}

	return prefix + short, nil
}

// Short is the NAME of a machine: its hostname without "herdr-".
func Short(hostname string) string {
	return strings.TrimPrefix(hostname, prefix)
}

// HomeTitle is the title of a machine's home volume, herdr-home-<name>.
func HomeTitle(hostname string) string {
	return "herdr-home-" + Short(hostname)
}
