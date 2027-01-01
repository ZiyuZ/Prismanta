package release

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var files = []string{app}
var legacyFiles = []string{app, File, File + ".version", "NOVA-LICENSE.txt", "Barlow-OFL.txt", "NotoSansSC-OFL.txt", "README.md", "README.zh-CN.md", "manifest.json"}

func archiveName(v string) string {
	return "Prismanta-Studio-" + v + "-windows-x64.zip"
}

// Bundle creates the complete Studio distribution and in-app update.
func Bundle(tag, dir, firmware, out string) error {
	if !ValidFirmwareVersion(Version) || tag != "v"+Version {
		return invalid
	}
	image, fw, err := readImage(firmware)
	if err != nil {
		return err
	}
	if fw != Version {
		return fmt.Errorf("firmware %q does not match Studio %q", fw, Version)
	}
	exe, err := os.ReadFile(filepath.Join(dir, app))
	if err != nil {
		return err
	}
	if !bytes.Contains(exe, image) {
		return errors.New("Studio does not embed the packaged firmware")
	}
	if err = os.MkdirAll(out, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(out, "bundle-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	z := zip.NewWriter(tmp)
	w, err := z.Create(app)
	if err != nil {
		return err
	}
	if _, err = w.Write(exe); err != nil {
		return err
	}
	if err = errors.Join(z.Close(), tmp.Close()); err != nil {
		return err
	}
	archive := archiveName(Version)
	dest := filepath.Join(out, archive)
	return os.Rename(tmp.Name(), dest)
}
