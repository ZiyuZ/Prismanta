package release

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

var files = []string{app, File, File + ".version", "NOVA-LICENSE.txt", "Barlow-OFL.txt", "NotoSansSC-OFL.txt", "README.md", "README.zh-CN.md", "manifest.json"}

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

// The archive also serves as the in-app update for Studio 0.3.0.
func Bundle(tag, dir, out string) error {
	if !ValidFirmwareVersion(Version) || tag != "v"+Version && !(tag == "studio-v0.3.1" && Version == "0.3.1") {
		return invalid
	}
	image, fw, err := readImage(filepath.Join(dir, File))
	if err != nil {
		return err
	}
	if fw != Version {
		return fmt.Errorf("firmware %q does not match Studio %q", fw, Version)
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
	for _, name := range files {
		w, err := z.Create(name)
		if err != nil {
			return err
		}
		switch name {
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
