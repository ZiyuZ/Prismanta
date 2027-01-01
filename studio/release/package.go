package release

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

var files = []string{app}
var legacyFiles = []string{app, File, File + ".version", "NOVA-LICENSE.txt", "Barlow-OFL.txt", "NotoSansSC-OFL.txt", "README.md", "README.zh-CN.md", "manifest.json"}

func archiveName(v string) string {
	return "Prismanta-Studio-" + v + "-windows-x64.zip"
}

type manifest struct {
	Tag      string `json:"tag"`
	Camera   string `json:"camera"`
	Stock    string `json:"stock"`
	Layout   string `json:"layout"`
	Firmware string `json:"firmware"`
}

func packageManifest(tag, fw string) manifest {
	return manifest{tag, "DC-G100D", "1.5/MC3231", "PMS2", fw}
}

// Existing Studio releases read this sidecar inside the distribution.
func firmwareStamp(v string, image []byte) string {
	return fmt.Sprintf("%s %x", v, sha256.Sum256(image))
}

// Bundle creates the complete Studio distribution and in-app update.
func Bundle(tag, dir, out string, legacy bool) error {
	if !ValidFirmwareVersion(Version) || tag != "v"+Version {
		return invalid
	}
	image, fw, err := readImage(filepath.Join(dir, File))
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
	sum := sha256.New()
	z := zip.NewWriter(io.MultiWriter(tmp, sum))
	entries := files
	if legacy {
		entries = legacyFiles
	}
	for _, name := range entries {
		w, err := z.Create(name)
		if err != nil {
			return err
		}
		switch name {
		case app:
			_, err = w.Write(exe)
		case File:
			_, err = w.Write(image)
		case File + ".version":
			_, err = fmt.Fprintln(w, firmwareStamp(Version, image))
		case "manifest.json":
			err = json.NewEncoder(w).Encode(packageManifest(tag, Version))
		default:
			f, e := os.Open(filepath.Join(dir, name))
			if e != nil {
				return e
			}
			_, err = io.Copy(w, f)
			f.Close()
		}
		if err != nil {
			return err
		}
	}
	if err = errors.Join(z.Close(), tmp.Close()); err != nil {
		return err
	}
	archive := archiveName(Version)
	dest := filepath.Join(out, archive)
	if err = os.Rename(tmp.Name(), dest); err != nil {
		return err
	}
	return os.WriteFile(dest+".sha256", fmt.Appendf(nil, "%x  %s\n", sum.Sum(nil), archive), 0600)
}
