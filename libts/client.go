package libts

import (
	"context"
	"errors"
	"runtime"

	"tailscale.com/client/tailscale"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
)

var ts = &tailscale.LocalClient{}

// ErrNoAddress is returned when a peer reported by the Tailscale daemon has no Tailscale IP
// addresses. The daemon builds the address list by filtering the node's addresses, so a peer can
// legitimately have none.
var ErrNoAddress = errors.New("peer has no Tailscale address")

// Return the Tailscale daemon status. Returns an error if the daemon is not running.
func Status(ctx context.Context) (*ipnstate.Status, error) {
	return ts.Status(ctx)
}

// Returns true if StartLoginInteractive will (probably) open the user's web browser.
// Can be used to decide whether to display UI elements related to interactive login.
func StartLoginInteractiveWillOpenBrowser() bool {
	return runtime.GOOS == "darwin"
}

// Start an interactive login flow. On macOS, this will automatically open the user's web browser.
func StartLoginInteractive(ctx context.Context) error {
	// Workaround for a Tailscale bug where Tailscale will go into the Starting... state
	// without populating the AuthURL when reauthenticating. For some reason, calling
	// Start first with no options makes the AuthURL populate.
	//
	// We need AuthURL so we can display UI elements related to the login process.
	err := ts.Start(ctx, ipn.Options{})
	if err != nil {
		return err
	}

	return ts.StartLoginInteractive(ctx)
}

// Ping a peer.
func PingPeer(ctx context.Context, peer *ipnstate.PeerStatus) (*ipnstate.PingResult, error) {
	if len(peer.TailscaleIPs) == 0 {
		return nil, ErrNoAddress
	}
	// Discovery ping is the most reliable because it doesn't rely on the host accepting ICMP or anything.
	// This is what `tailscale ping` uses by default.
	result, err := ts.Ping(ctx, peer.TailscaleIPs[0], tailcfg.PingDisco)
	if err != nil {
		return nil, err
	}
	// The daemon reports some failures, such as an expired peer key, inside of a successful response
	// with no latency.
	if result.Err != "" {
		return nil, errors.New(result.Err)
	}
	return result, nil
}

// Logs you out.
func Logout(ctx context.Context) error {
	return ts.Logout(ctx)
}

// Get current preferences.
func Prefs(ctx context.Context) (*ipn.Prefs, error) {
	return ts.GetPrefs(ctx)
}

// Update preferences.
func EditPrefs(ctx context.Context, maskedPrefs *ipn.MaskedPrefs) error {
	_, err := ts.EditPrefs(ctx, maskedPrefs)
	return err
}

// Returns true if the user has write permissions to the Tailscale config.
// If false, the user may have to run tsui with sudo.
func CanWrite(ctx context.Context) bool {
	err := EditPrefs(ctx, &ipn.MaskedPrefs{})
	return err == nil
}

// Return the tailnet lock status of the current node.
func LockStatus(ctx context.Context) (*ipnstate.NetworkLockStatus, error) {
	return ts.NetworkLockStatus(ctx)
}

// Start the Tailscale daemon.
func Up(ctx context.Context) error {
	return EditPrefs(ctx, &ipn.MaskedPrefs{
		Prefs: ipn.Prefs{
			WantRunning: true,
		},
		WantRunningSet: true,
	})
}

// Stop the Tailscale daemon.
func Down(ctx context.Context) error {
	return EditPrefs(ctx, &ipn.MaskedPrefs{
		Prefs: ipn.Prefs{
			WantRunning: false,
		},
		WantRunningSet: true,
	})
}

// Set the exit node to the given peer, or clear the exit node if peer is nil.
func SetExitNode(ctx context.Context, peer *ipnstate.PeerStatus) error {
	var prefs ipn.Prefs

	if peer == nil {
		prefs.ClearExitNode()
	} else {
		if len(peer.TailscaleIPs) == 0 {
			return ErrNoAddress
		}

		status, err := ts.Status(ctx)
		if err != nil {
			return err
		}

		// This fails if the peer has left the network or stopped offering an exit node. Applying the
		// empty prefs anyway would clear the current exit node.
		err = prefs.SetExitNodeIP(peer.TailscaleIPs[0].String(), status)
		if err != nil {
			return err
		}
	}

	_, err := ts.EditPrefs(ctx, &ipn.MaskedPrefs{
		Prefs:         prefs,
		ExitNodeIDSet: true,
		ExitNodeIPSet: true,
	})
	if err != nil {
		return err
	}

	return nil
}

// Start or stop advertising this node as an exit node. Other advertised routes,
// such as subnet routes, are kept.
func SetAdvertiseExitNode(ctx context.Context, advertise bool) error {
	// AdvertiseRoutes replaces the whole list, so start from the current routes.
	current, err := ts.GetPrefs(ctx)
	if err != nil {
		return err
	}

	prefs := ipn.Prefs{AdvertiseRoutes: current.AdvertiseRoutes}
	prefs.SetAdvertiseExitNode(advertise)

	return EditPrefs(ctx, &ipn.MaskedPrefs{
		Prefs:              prefs,
		AdvertiseRoutesSet: true,
	})
}
