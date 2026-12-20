//go:build !cgo

package clipboard

func writeX11String(string) error {
	return errUnavailable
}
