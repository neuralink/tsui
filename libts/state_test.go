package libts

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/views"
)

// The LocalClient builds its HTTP client on first use, so Dial reads the
// address of the current test's server instead of capturing it.
var fakeLocalAPIAddr string

// Points the package's LocalClient at a fake LocalAPI serving the given status.
func useFakeLocalAPI(t *testing.T, status *ipnstate.Status) {
	responses := map[string]any{
		"/localapi/v0/status":     status,
		"/localapi/v0/prefs":      ipn.NewPrefs(),
		"/localapi/v0/tka/status": &ipnstate.NetworkLockStatus{},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response, ok := responses[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)

	fakeLocalAPIAddr = server.Listener.Addr().String()
	ts.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", fakeLocalAPIAddr)
	}
}

func TestGetStateOnTaggedNode(t *testing.T) {
	// Tailscale reports every tagged node as owned by the same "tagged-devices"
	// user, so on a tagged node the other tagged peers share its UserID.
	const taggedDevices, alice tailcfg.UserID = 1, 2
	tags := views.SliceOf([]string{"tag:server"})

	server := &ipnstate.PeerStatus{ID: "server", DNSName: "server.example.ts.net.", UserID: taggedDevices, Tags: &tags}
	laptop := &ipnstate.PeerStatus{ID: "laptop", DNSName: "laptop.example.ts.net.", UserID: alice}
	useFakeLocalAPI(t, &ipnstate.Status{
		BackendState: "Running",
		Self:         &ipnstate.PeerStatus{ID: "self", DNSName: "self.example.ts.net.", UserID: taggedDevices, Tags: &tags},
		Peer: map[key.NodePublic]*ipnstate.PeerStatus{
			key.NewNode().Public(): server,
			key.NewNode().Public(): laptop,
		},
		User: map[tailcfg.UserID]tailcfg.UserProfile{
			taggedDevices: {ID: taggedDevices, LoginName: "tagged-devices"},
			alice:         {ID: alice, LoginName: "alice@example.com", DisplayName: "Alice"},
		},
	})

	state, err := GetState(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if len(state.TaggedNodes) != 1 || state.TaggedNodes[0].ID != server.ID {
		t.Errorf("TaggedNodes = %v, want only %s", peerIDs(state.TaggedNodes), server.ID)
	}
	if len(state.MyNodes) != 0 {
		t.Errorf("MyNodes = %v, want none", peerIDs(state.MyNodes))
	}
	if nodes := state.OwnedNodes["Alice"]; len(nodes) != 1 || nodes[0].ID != laptop.ID {
		t.Errorf(`OwnedNodes["Alice"] = %v, want only %s`, peerIDs(nodes), laptop.ID)
	}
}

func peerIDs(peers []*ipnstate.PeerStatus) []tailcfg.StableNodeID {
	ids := make([]tailcfg.StableNodeID, len(peers))
	for i, peer := range peers {
		ids[i] = peer.ID
	}
	return ids
}
