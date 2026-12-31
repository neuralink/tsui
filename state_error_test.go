package main

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Run a command like the bubbletea runtime does, and return the first message it produces, or nil
// if there is none before the status bar timers could fire.
func firstImmediateMsg(cmd tea.Cmd) tea.Msg {
	msgs := make(chan tea.Msg, 8)
	go func() {
		msg := cmd()
		batch, ok := msg.(tea.BatchMsg)
		if !ok {
			msgs <- msg
			return
		}
		for _, c := range batch {
			go func() { msgs <- c() }()
		}
	}()

	select {
	case msg := <-msgs:
		return msg
	case <-time.After(500 * time.Millisecond):
		return nil
	}
}

// Make every LocalAPI call fail immediately, as when the daemon isn't running.
func failStateFetches(t *testing.T) {
	t.Helper()
	oldCtx := ctx
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	ctx = canceled
	t.Cleanup(func() { ctx = oldCtx })
}

func TestFailedStateFetchIsNotRetriedImmediately(t *testing.T) {
	failStateFetches(t)

	next, cmd := model{}.Update(updateState())
	if m := next.(model); m.statusText == "" || m.statusType != statusTypeError {
		t.Fatalf("expected the failure in the status bar, got %q", m.statusText)
	}
	if msg := firstImmediateMsg(cmd); msg != nil {
		t.Fatalf("a failed state fetch triggered another one, which returned %T", msg)
	}
}

func TestFailedActionStillRefreshesState(t *testing.T) {
	failStateFetches(t)

	_, cmd := model{}.Update(errorMsg(errors.New("couldn't edit prefs")))
	if firstImmediateMsg(cmd) == nil {
		t.Fatal("expected a state fetch after a failed action")
	}
}
