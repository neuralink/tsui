package libts

import (
	"context"
	"testing"

	"tailscale.com/ipn/ipnstate"
)

// A peer can legitimately have no Tailscale addresses: the daemon builds the address list by
// filtering the node's addresses, so a node without one yields an empty slice. Pinging such a peer
// must return an error rather than index into the empty slice.
func TestPingPeerWithoutAddresses(t *testing.T) {
	peer := &ipnstate.PeerStatus{ID: "n123", HostName: "peer-without-addresses"}

	if _, err := PingPeer(context.Background(), peer); err == nil {
		t.Fatal("expected an error for a peer with no Tailscale addresses")
	}
}
