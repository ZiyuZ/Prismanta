//go:build studio_release

package release

import (
	"bytes"
	"golang.org/x/sys/windows"
)

// Resource 11 is built from the same image as the update archive.
func BundledFirmware(_ string) ([]byte, error) {
	id, err := windows.FindResource(0, windows.ResourceID(11), windows.RT_RCDATA)
	if err != nil {
		return nil, ErrImage
	}
	data, err := windows.LoadResourceData(0, id)
	if err != nil {
		return nil, ErrImage
	}
	image, v, err := validateImage(data)
	if err != nil || v != Version {
		return nil, ErrImage
	}
	return bytes.Clone(image), nil
}
