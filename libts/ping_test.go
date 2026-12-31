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
	"tailscale.com/ipn/ipnstate"
)

// The daemon answers a ping it could not send with HTTP 200 and the reason in PingResult.Err. That
// must not be mistaken for a reply with a latency of 0ms.
func TestPingPeerReportsResultError(t *testing.T) {
	var response ipnstate.PingResult
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/localapi/v0/ping" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(response)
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

	peer := &ipnstate.PeerStatus{TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.1")}}

	response = ipnstate.PingResult{Err: "peer's node key has expired"}
	if result, err := PingPeer(context.Background(), peer); err == nil {
		t.Errorf("expected an error for a failed ping, got latency %vs", result.LatencySeconds)
	}

	response = ipnstate.PingResult{LatencySeconds: 0.025}
	result, err := PingPeer(context.Background(), peer)
	if err != nil {
		t.Fatalf("PingPeer: %v", err)
	}
	if result.LatencySeconds != 0.025 {
		t.Errorf("latency = %vs, want 0.025s", result.LatencySeconds)
	}
}
