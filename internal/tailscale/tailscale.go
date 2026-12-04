// Package tailscale removes a deleted machine's node from the tailnet. The machines join with reusable,
// non-ephemeral keys, so that a machine autostop powered off stays in the tailnet; a deleted one therefore
// has to be removed through the API.
package tailscale

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// BaseURL is the Tailscale API.
const BaseURL = "https://api.tailscale.com/api/v2"

// Tag is the ACL tag every herdr machine joins with. Only nodes with it are removed, so a person's laptop
// that happens to share the hostname never is.
const Tag = "tag:herdr"

// Client talks to the Tailscale API with an access token that may delete devices.
type Client struct {
	BaseURL string
	Key     string
	HTTP    *http.Client
}

type device struct {
	ID       string   `json:"id"`
	Hostname string   `json:"hostname"`
	Tags     []string `json:"tags"`
}

// RemoveNodes removes every node named hostname with Tag from the tailnet, and returns their ids.
func (c Client) RemoveNodes(ctx context.Context, hostname string) ([]string, error) {
	var list struct {
		Devices []device `json:"devices"`
	}
	if err := c.do(ctx, http.MethodGet, "/tailnet/-/devices", &list); err != nil {
		return nil, fmt.Errorf("list the tailnet devices: %w", err)
	}

	var removed []string

	for _, d := range list.Devices {
		if d.Hostname != hostname || !slices.Contains(d.Tags, Tag) {
			continue
		}

		if err := c.do(ctx, http.MethodDelete, "/device/"+url.PathEscape(d.ID), nil); err != nil {
			return removed, fmt.Errorf("remove tailnet node %s (%s): %w", hostname, d.ID, err)
		}

		removed = append(removed, d.ID)
	}

	return removed, nil
}

func (c Client) do(ctx context.Context, method, path string, into any) error {
	base := c.BaseURL
	if base == "" {
		base = BaseURL
	}

	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(base, "/")+path, nil)
	if err != nil {
		return err
	}

	req.Header.Set("Authorization", "Bearer "+c.Key)

	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode/100 != 2 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))

		return fmt.Errorf("%s %s: %s: %s", method, path, resp.Status, strings.TrimSpace(string(body)))
	}

	if into == nil {
		return nil
	}

	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}

	return nil
}
