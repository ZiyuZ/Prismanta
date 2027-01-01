//go:build !studio_release

package release

import "path/filepath"

func BundledFirmware(dir string) ([]byte, error) {
	return ReadFirmware(filepath.Join(dir, File))
}
