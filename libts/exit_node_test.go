package libts

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"tailscale.com/client/tailscale"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/key"
)

// The menu can offer an exit node that the daemon no longer accepts, because it is only refreshed
// every few seconds. Selecting one must fail and leave the current exit node in place.
func TestSetExitNode(t *testing.T) {
	current := netip.MustParseAddr("100.64.0.1")
	selected := netip.MustParseAddr("100.64.0.2")

	tests := []struct {
		name string
		// The selected peer as the daemon now sees it, or nil if it is gone.
		peer    *ipnstate.PeerStatus
		want    netip.Addr
		wantErr bool
	}{
		{
			name: "available",
			peer: &ipnstate.PeerStatus{TailscaleIPs: []netip.Addr{selected}, ExitNodeOption: true},
			want: selected,
		},
		{
			name:    "no longer an exit node",
			peer:    &ipnstate.PeerStatus{TailscaleIPs: []netip.Addr{selected}},
			want:    current,
			wantErr: true,
		},
		{
			name:    "left the network",
			want:    current,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status := &ipnstate.Status{BackendState: "Running"}
			if tt.peer != nil {
				status.Peer = map[key.NodePublic]*ipnstate.PeerStatus{key.NewNode().Public(): tt.peer}
			}
			prefs := ipn.NewPrefs()
			prefs.ExitNodeIP = current

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /localapi/v0/status":
					json.NewEncoder(w).Encode(status)
				case "PATCH /localapi/v0/prefs":
					var mp ipn.MaskedPrefs
					if err := json.NewDecoder(r.Body).Decode(&mp); err != nil {
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					prefs.ApplyEdits(&mp)
					json.NewEncoder(w).Encode(prefs)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			oldTS := ts
			ts = &tailscale.LocalClient{
				Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
					var d net.Dialer
					return d.DialContext(ctx, "tcp", server.Listener.Addr().String())
				},
			}
			defer func() { ts = oldTS }()

			err := SetExitNode(context.Background(), &ipnstate.PeerStatus{
				TailscaleIPs:   []netip.Addr{selected},
				ExitNodeOption: true,
			})
			if (err != nil) != tt.wantErr {
				t.Errorf("SetExitNode() error = %v, want error: %v", err, tt.wantErr)
			}
			if prefs.ExitNodeIP != tt.want {
				t.Errorf("exit node = %v, want %v", prefs.ExitNodeIP, tt.want)
			}
		})
	}
}
