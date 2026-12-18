//go:build !cgo

package clipboard

func writeString(str string) error {
	return writeCommand("pbcopy", str)
}
