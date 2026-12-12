package libts

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"sync"
	"testing"

	"tailscale.com/client/tailscale"
	"tailscale.com/ipn"
)

// Point the client at a fake LocalAPI that applies prefs edits the way
// tailscaled does, and return the fake daemon's prefs.
func fakeDaemon(t *testing.T, routes ...string) *ipn.Prefs {
	t.Helper()

	var mu sync.Mutex
	prefs := ipn.NewPrefs()
	for _, r := range routes {
		prefs.AdvertiseRoutes = append(prefs.AdvertiseRoutes, netip.MustParsePrefix(r))
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/localapi/v0/prefs" {
			http.NotFound(w, r)
			return
		}

		mu.Lock()
		defer mu.Unlock()

		switch r.Method {
		case http.MethodGet:
		case http.MethodPatch:
			var mp ipn.MaskedPrefs
			if err := json.NewDecoder(r.Body).Decode(&mp); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			prefs.ApplyEdits(&mp)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		json.NewEncoder(w).Encode(prefs)
	}))
	t.Cleanup(server.Close)

	oldTS := ts
	ts = &tailscale.LocalClient{
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp", server.Listener.Addr().String())
		},
	}
	t.Cleanup(func() { ts = oldTS })

	return prefs
}

func TestSetAdvertiseExitNodeKeepsSubnetRoutes(t *testing.T) {
	ctx := context.Background()
	daemon := fakeDaemon(t, "192.168.1.0/24")

	steps := []struct {
		advertise bool
		want      []string
	}{
		{true, []string{"192.168.1.0/24", "0.0.0.0/0", "::/0"}},
		{true, []string{"192.168.1.0/24", "0.0.0.0/0", "::/0"}},
		{false, []string{"192.168.1.0/24"}},
		{false, []string{"192.168.1.0/24"}},
	}

	for _, step := range steps {
		if err := SetAdvertiseExitNode(ctx, step.advertise); err != nil {
			t.Fatalf("SetAdvertiseExitNode(%v): %v", step.advertise, err)
		}

		var got []string
		for _, r := range daemon.AdvertiseRoutes {
			got = append(got, r.String())
		}
		if !slices.Equal(got, step.want) {
			t.Fatalf("after SetAdvertiseExitNode(%v), routes = %v, want %v", step.advertise, got, step.want)
		}
		if daemon.AdvertisesExitNode() != step.advertise {
			t.Fatalf("after SetAdvertiseExitNode(%v), AdvertisesExitNode() = %v", step.advertise, daemon.AdvertisesExitNode())
		}
	}
}
