package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neuralinkcorp/tsui/ui"
	"tailscale.com/ipn/ipnstate"
)

func TestMachineDetailsSubmenuExpiredKey(t *testing.T) {
	now := time.Now()
	keyExpiry := now.Add(-72 * time.Hour)
	peer := &ipnstate.PeerStatus{
		DNSName:   "laptop.example.ts.net.",
		KeyExpiry: &keyExpiry,
		Expired:   true,
	}

	rendered := buildMachineDetailsSubmenu(peer, now).Render(true, 40, 60)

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

func TestNetworkDeviceDetailsOnDemand(t *testing.T) {
	peers := []*ipnstate.PeerStatus{
		{DNSName: "laptop.example.com."},
		{DNSName: "desktop.example.com."},
	}
	var menu ui.Submenu
	previous := buildNetworkDevicesSubmenuSection("My Devices", peers)
	menu.SetItems(previous)
	items := buildNetworkDevicesSubmenuSection("My Devices", peers)
	menu.SetItems(items)
	if previous[1].(*ui.LabeledSubmenuItem).ChildSubmenu != nil {
		t.Fatal("refresh built details for a discarded device")
	}

	first := items[1].(*ui.LabeledSubmenuItem)
	second := items[2].(*ui.LabeledSubmenuItem)
	if first.ChildSubmenu != nil || second.ChildSubmenu != nil {
		t.Fatal("built machine details before showing the menu")
	}

	menu.CursorDown()
	if !strings.Contains(menu.Render(true, 30, 90), "desktop.example.com") {
		t.Fatal("missing preview for the selected device")
	}
	details := second.ChildSubmenu
	if first.ChildSubmenu != nil || details == nil {
		t.Fatal("expected details only for the selected device")
	}
	if !menu.OpenChildSubmenu() {
		t.Fatal("could not open the previewed device")
	}
	menu.CursorDown()
	if second.ChildSubmenu != details {
		t.Fatal("navigation rebuilt the selected device's details")
	}

	peers[1] = &ipnstate.PeerStatus{DNSName: "renamed.example.com."}
	menu.SetItems(buildNetworkDevicesSubmenuSection("My Devices", peers))
	if !menu.HasOpenChildSubmenu() || !strings.Contains(menu.Render(true, 30, 90), "renamed.example.com") {
		t.Fatal("open details did not refresh with the peer list")
	}
}

func BenchmarkNetworkDevicesRefresh(b *testing.B) {
	peers := make([]*ipnstate.PeerStatus, 1000)
	for i := range peers {
		peers[i] = &ipnstate.PeerStatus{DNSName: fmt.Sprintf("device-%d.example.com.", i), OS: "linux"}
	}
	var menu ui.Submenu
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		menu.SetItems(buildNetworkDevicesSubmenuSection("My Devices", peers))
	}
}
