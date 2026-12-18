//go:build !cgo && (darwin || linux)

package clipboard

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteStringWithoutCgo(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")

	const text = "example.ts.net"
	if err := WriteString(text); !errors.Is(err, errUnavailable) {
		t.Fatalf("without a clipboard command, got %v, want %v", err, errUnavailable)
	}

	name := "wl-copy"
	if runtime.GOOS == "darwin" {
		name = "pbcopy"
	}
	command := filepath.Join(dir, name)
	if err := os.WriteFile(command, []byte("#!/bin/sh\n/bin/cat > \"$0.stdin\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := WriteString(text); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(command + ".stdin")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != text {
		t.Fatalf("%s received %q, want %q", name, got, text)
	}
}
