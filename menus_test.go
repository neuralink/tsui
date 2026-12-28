package main

import (
	"strings"
	"testing"
	"time"

	"github.com/neuralinkcorp/tsui/ui"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
)

func TestNetworkDevicesWithoutOwnerName(t *testing.T) {
	m := model{
		deviceInfo:     &ui.AppmenuItem{},
		exitNodes:      &ui.AppmenuItem{},
		networkDevices: &ui.AppmenuItem{},
		settings:       &ui.AppmenuItem{},
	}
	m.state.BackendState = ipn.Running
	m.state.Self = &ipnstate.PeerStatus{}
	m.state.Prefs = ipn.NewPrefs()
	m.state.OwnedNodeKeys = []string{"", "Alice"}
	m.state.OwnedNodes = map[string][]*ipnstate.PeerStatus{
		"":      {{DNSName: "laptop.example.ts.net."}},
		"Alice": {{DNSName: "desktop.example.ts.net."}},
	}

	m.updateMenus()

	rendered := m.networkDevices.Submenu.Render(false, 20, 45)
	for _, label := range []string{"<none>", "laptop", "Alice", "desktop"} {
		if strings.Count(rendered, label) != 1 {
			t.Errorf("expected %q once in Network Devices:\n%s", label, rendered)
		}
	}
}

func TestMachineDetailsSubmenuExpiredKey(t *testing.T) {
	keyExpiry := time.Now().Add(-72 * time.Hour)
	peer := &ipnstate.PeerStatus{
		DNSName:   "laptop.example.ts.net.",
		KeyExpiry: &keyExpiry,
		Expired:   true,
	}

	rendered := buildMachineDetailsSubmenu(peer).Render(true, 40, 60)

	for _, line := range strings.Split(rendered, "\n") {
		if strings.Contains(line, "Key Expiry") {
			if !strings.Contains(line, "Expired") {
				t.Fatalf("expected expired key to be shown as Expired, got %q", line)
			}
			return
		}
	}
	t.Fatalf("Key Expiry item not rendered:\n%s", rendered)
}

func TestExitNodeSelectionIsRevertedWhenTheSelectionFails(t *testing.T) {
	// A peer with no Tailscale addresses makes SetExitNode fail before it reaches the daemon, so
	// this exercises the error path without one.
	peer := &ipnstate.PeerStatus{ID: "n123", HostName: "addressless"}
	item := buildExitNodeItem(peer, "", false)

	// ToggleableSubmenuItem.onActivate sets this before the command runs.
	item.IsActive = true
	msg := item.OnActivate()

	if _, ok := msg.(errorMsg); !ok {
		t.Fatalf("expected errorMsg for a failed selection, got %T", msg)
	}
	if item.IsActive {
		t.Fatal("exit node item stayed active after the selection failed")
	}
}
