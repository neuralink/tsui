package main

import (
	"context"
	"net/netip"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/neuralinkcorp/tsui/libts"
	"github.com/neuralinkcorp/tsui/ui"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tailcfg"
)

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

func TestExitNodeSelectionIsRestoredWhenTheSelectionFails(t *testing.T) {
	valid := &ipnstate.PeerStatus{
		ID:           "n1",
		HostName:     "valid",
		DNSName:      "valid.example.ts.net.",
		TailscaleIPs: []netip.Addr{netip.MustParseAddr("100.64.0.1")},
		Online:       true,
	}
	addressless := &ipnstate.PeerStatus{
		ID:       "n2",
		HostName: "addressless",
		DNSName:  "addressless.example.ts.net.",
		Online:   true,
	}

	// A fake daemon that remembers the exit node the last successful selection set.
	var current *tailcfg.StableNodeID
	t.Cleanup(func() { setExitNode, getState = libts.SetExitNode, libts.GetState })
	setExitNode = func(_ context.Context, peer *ipnstate.PeerStatus) error {
		switch {
		case peer == nil:
			current = nil
		case len(peer.TailscaleIPs) == 0:
			return libts.ErrNoAddress
		default:
			id := peer.ID
			current = &id
		}
		return nil
	}
	getState = func(_ context.Context) (libts.State, error) {
		return libts.State{
			Prefs:           ipn.NewPrefs(),
			BackendState:    ipn.Running,
			Self:            &ipnstate.PeerStatus{ID: "self", DNSName: "self.example.ts.net."},
			ExitNodes:       []*ipnstate.PeerStatus{valid, addressless},
			CurrentExitNode: current,
		}, nil
	}

	m := model{
		deviceInfo:     &ui.AppmenuItem{Label: "This Device"},
		exitNodes:      &ui.AppmenuItem{Label: "Exit Nodes", Submenu: ui.Submenu{Exclusivity: ui.SubmenuExclusivityOne}},
		networkDevices: &ui.AppmenuItem{Label: "Network Devices"},
		settings:       &ui.AppmenuItem{Label: "Settings"},
		state: libts.State{
			Prefs:        ipn.NewPrefs(),
			BackendState: ipn.Running,
			Self:         &ipnstate.PeerStatus{ID: "self", DNSName: "self.example.ts.net."},
			ExitNodes:    []*ipnstate.PeerStatus{valid, addressless},
		},
	}
	m.updateMenus()

	submenu := &m.exitNodes.Submenu
	active := func(label string) bool {
		t.Helper()
		for _, item := range submenu.Items() {
			if toggle, ok := item.(*ui.ToggleableSubmenuItem); ok && toggle.Label == label {
				return toggle.IsActive
			}
		}
		t.Fatalf("no exit-node item labelled %q", label)
		return false
	}
	// Move to the item with this label and activate it through the submenu, as the key handler
	// does, then run the command it returns.
	activate := func(label string) tea.Msg {
		t.Helper()
		for i, item := range submenu.Items() {
			if toggle, ok := item.(*ui.ToggleableSubmenuItem); !ok || toggle.Label != label {
				continue
			}
			for submenu.Cursor() < i {
				submenu.CursorDown()
			}
			for submenu.Cursor() > i {
				submenu.CursorUp()
			}
			cmd := submenu.Activate()
			if cmd == nil {
				t.Fatalf("no command for %q", label)
			}
			return cmd()
		}
		t.Fatalf("no exit-node item labelled %q", label)
		return nil
	}
	update := func(msg tea.Msg) {
		t.Helper()
		next, _ := m.Update(msg)
		m = next.(model)
	}

	// Select a peer that has an address. The daemon applies it and reports it back.
	update(activate("valid"))
	if !active("valid") {
		t.Fatal("menu does not show the peer that was just selected as the exit node")
	}

	// Select the peer without an address. The selection fails, and the menu has to keep showing
	// the peer the daemon is still using rather than an empty selection.
	update(activate("addressless"))
	if !active("valid") {
		t.Fatal("menu lost the exit node the daemon is still using after a failed selection")
	}
	if active("addressless") {
		t.Fatal("menu shows an exit node that was never selected")
	}
	if m.statusType != statusTypeError {
		t.Fatalf("expected an error status, got %v", m.statusType)
	}
}
