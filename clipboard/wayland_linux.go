package clipboard

import (
	"os"
	"os/exec"
)

func writeString(str string) error {
	return writeLinuxString(str, os.Getenv("WAYLAND_DISPLAY"), exec.LookPath, writeWaylandString, writeX11String)
}

func writeLinuxString(
	str string,
	waylandDisplay string,
	lookPath func(string) (string, error),
	writeWayland func(string) error,
	writeX11 func(string) error,
) error {
	if waylandDisplay != "" {
		if _, err := lookPath("wl-copy"); err == nil {
			if err := writeWayland(str); err == nil {
				return nil
			}
		}
	}

	return writeX11(str)
}

func writeWaylandString(str string) error {
	return writeCommand("wl-copy", str)
}
