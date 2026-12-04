package tailscale_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/specsnl/herdrctl/internal/tailscale"
)

// fakeAPI serves the devices list and records the deletes. deleteStatus is the answer to a delete.
func fakeAPI(t *testing.T, deleteStatus int) (*httptest.Server, *[]string) {
	t.Helper()

	var (
		mu      sync.Mutex
		deleted []string
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v2/tailnet/-/devices", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tskey-api-x" {
			http.Error(w, `{"message":"unauthorized"}`, http.StatusUnauthorized)

			return
		}

		_, _ = w.Write([]byte(`{"devices":[
			{"id":"n1","hostname":"herdr-t1","tags":["tag:herdr"]},
			{"id":"n2","hostname":"herdr-t1","tags":["tag:herdr"]},
			{"id":"n3","hostname":"herdr-t1"},
			{"id":"n4","hostname":"herdr-t2","tags":["tag:herdr"]}]}`))
	})
	mux.HandleFunc("DELETE /api/v2/device/{id}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()

		deleted = append(deleted, r.PathValue("id"))
		mu.Unlock()

		w.WriteHeader(deleteStatus)
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	return srv, &deleted
}

func TestRemoveNodes(t *testing.T) {
	srv, deleted := fakeAPI(t, http.StatusOK)
	c := tailscale.Client{BaseURL: srv.URL + "/api/v2", Key: "tskey-api-x", HTTP: srv.Client()}

	removed, err := c.RemoveNodes(context.Background(), "herdr-t1")
	if err != nil {
		t.Fatalf("RemoveNodes: %v", err)
	}

	// n3 has the name but not the tag: someone else's node.
	if want := []string{"n1", "n2"}; !slices.Equal(removed, want) || !slices.Equal(*deleted, want) {
		t.Errorf("removed %v, deleted %v; want %v", removed, *deleted, want)
	}
}

func TestRemoveNodes_None(t *testing.T) {
	srv, deleted := fakeAPI(t, http.StatusOK)
	c := tailscale.Client{BaseURL: srv.URL + "/api/v2", Key: "tskey-api-x", HTTP: srv.Client()}

	removed, err := c.RemoveNodes(context.Background(), "herdr-t9")
	if err != nil || removed != nil || len(*deleted) != 0 {
		t.Errorf("RemoveNodes = %v, %v; deleted %v", removed, err, *deleted)
	}
}

func TestRemoveNodes_Errors(t *testing.T) {
	srv, _ := fakeAPI(t, http.StatusForbidden)

	bad := tailscale.Client{BaseURL: srv.URL + "/api/v2", Key: "wrong", HTTP: srv.Client()}
	if _, err := bad.RemoveNodes(context.Background(), "herdr-t1"); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("RemoveNodes with a bad key: %v, want a 401", err)
	}

	forbidden := tailscale.Client{BaseURL: srv.URL + "/api/v2", Key: "tskey-api-x", HTTP: srv.Client()}
	if _, err := forbidden.RemoveNodes(context.Background(), "herdr-t1"); err == nil || !strings.Contains(err.Error(), "403") {
		t.Errorf("RemoveNodes when a delete is refused: %v, want a 403", err)
	}
}
