package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"tailscale.com/ipn"
)

func TestLoadingAnimationStartsWithWindowSize(t *testing.T) {
	var m model
	next, cmd := m.Update(stateMsg{BackendState: ipn.NoState})
	if cmd != nil {
		t.Fatal("started animation before the first window size")
	}

	_, cmd = next.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if cmd == nil {
		t.Fatal("expected a screen clear and an animation tick")
	}
	if batch, ok := cmd().(tea.BatchMsg); !ok || len(batch) != 2 {
		t.Fatal("first resize should clear the screen and start the animation")
	}
}

func TestLoadingAnimationTicks(t *testing.T) {
	m := model{terminalWidth: 100, terminalHeight: 30}
	update := func(msg tea.Msg) tea.Cmd {
		next, cmd := m.Update(msg)
		m = next.(model)
		return cmd
	}

	loading := stateMsg{BackendState: ipn.Starting}
	reauth := stateMsg{BackendState: ipn.Starting, AuthURL: "https://example.com"}
	if update(loading) == nil {
		t.Fatal("expected a tick while starting")
	}
	// The first tick is still pending, even if loading briefly disappears.
	for _, state := range []stateMsg{loading, reauth, loading} {
		if update(state) != nil {
			t.Fatal("scheduled another tick while one was pending")
		}
	}
	if update(animationTickMsg{}) == nil || m.animationT != 1 {
		t.Fatal("expected the next frame and another tick")
	}

	update(reauth)
	if update(animationTickMsg{}) != nil || m.animationT != 1 {
		t.Fatal("late tick kept the animation running during reauthentication")
	}
	if update(loading) == nil {
		t.Fatal("animation did not restart")
	}
}
