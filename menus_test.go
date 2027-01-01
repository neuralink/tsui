package main

import (
	"strings"
	"testing"
	"time"

	"github.com/neuralinkcorp/tsui/ui"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/key"
)

func runningMenuModel() model {
	m := model{
		deviceInfo:     &ui.AppmenuItem{},
		exitNodes:      &ui.AppmenuItem{},
		networkDevices: &ui.AppmenuItem{},
		settings:       &ui.AppmenuItem{},
	}
	m.state.BackendState = ipn.Running
	m.state.Self = &ipnstate.PeerStatus{}
	m.state.Prefs = ipn.NewPrefs()
	return m
}

func TestNetworkDevicesWithoutOwnerName(t *testing.T) {
	m := runningMenuModel()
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

func TestNetworkDeviceSelectionOnRefresh(t *testing.T) {
	m := runningMenuModel()
	alpha := &ipnstate.PeerStatus{ID: "n1", DNSName: "alpha.example.ts.net."}
	beta := &ipnstate.PeerStatus{ID: "n2", PublicKey: key.NewNode().Public(), DNSName: "beta.example.ts.net."}
	m.state.MyNodes = []*ipnstate.PeerStatus{beta}
	m.updateMenus()
	m.menu.CursorDown()
	m.menu.CursorDown()
	m.menu.Activate()
	if !m.menu.OpenChildSubmenu() {
		t.Fatal("could not open machine details")
	}
	m.menu.CursorDown() // Full Domain

	m.state.MyNodes = []*ipnstate.PeerStatus{alpha, beta}
	m.updateMenus()
	devices := &m.networkDevices.Submenu
	// At this height only the selected field fits between the overflow indicators.
	if got := devices.Render(true, 3, 90); !devices.HasOpenChildSubmenu() || !strings.Contains(got, "beta.example.ts.net") {
		t.Errorf("expected beta's full domain after inserting alpha, got\n%s", got)
	}

	// Move the selected device to a different section under a new name.
	m.menu.CloseChildSubmenu()
	m.state.MyNodes = []*ipnstate.PeerStatus{alpha}
	m.state.TaggedNodes = []*ipnstate.PeerStatus{{ID: beta.ID, DNSName: "renamed.example.ts.net."}}
	m.updateMenus()
	// Both devices lack addresses, so activation identifies the target without writing to the clipboard.
	cmd := m.menu.Activate()
	if cmd == nil {
		t.Fatal("expected the selected device's copy action")
	}
	if got, ok := cmd().(errorMsg); !ok || got.Error() != "renamed has no Tailscale address" {
		t.Errorf("expected the renamed device's copy action, got %v", got)
	}
}

func TestNetworkDeviceSelectionWithoutID(t *testing.T) {
	alpha := &ipnstate.PeerStatus{PublicKey: key.NewNode().Public(), DNSName: "alpha.example.ts.net."}
	beta := &ipnstate.PeerStatus{PublicKey: key.NewNode().Public(), DNSName: "beta.example.ts.net."}
	var devices ui.Submenu
	devices.SetItems(buildNetworkDevicesSubmenuSection("My Devices", []*ipnstate.PeerStatus{beta}))
	devices.SetItems(buildNetworkDevicesSubmenuSection("My Devices", []*ipnstate.PeerStatus{alpha, beta}))
	if got := devices.Render(true, 20, 90); !strings.Contains(got, "beta.example.ts.net") {
		t.Errorf("expected the device with beta's public key, got\n%s", got)
	}
}

func TestNetworkDeviceRemovedWhileViewingDetails(t *testing.T) {
	m := runningMenuModel()
	m.state.MyNodes = []*ipnstate.PeerStatus{{ID: "n1", DNSName: "server.example.ts.net."}}
	m.updateMenus()
	m.menu.CursorDown()
	m.menu.CursorDown()
	m.menu.Activate()
	if !m.menu.OpenChildSubmenu() {
		t.Fatal("could not open machine details")
	}

	// Even a device with the same name in the same row is a different target.
	m.state.MyNodes = []*ipnstate.PeerStatus{{ID: "n2", DNSName: "server.example.ts.net."}}
	m.updateMenus()
	if m.menu.IsSubmenuOpen() || m.networkDevices.Submenu.HasOpenChildSubmenu() {
		t.Fatal("kept focus on a replacement device")
	}
	if cmd := m.menu.Activate(); cmd != nil || !m.menu.IsSubmenuOpen() {
		t.Fatal("expected Enter to reopen Network Devices without copying")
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
