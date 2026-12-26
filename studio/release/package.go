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
	"strings"
)

var firmwareFiles = []string{File, File + ".version", "NOVA-LICENSE.txt", "Barlow-OFL.txt", "NotoSansSC-OFL.txt", "README.md", "README.zh-CN.md", "manifest.json"}
var files = append([]string{"prismanta-sim.exe", "prismanta_sim.dll", app}, firmwareFiles...)

func archiveName(v string, studio bool) string {
	if studio {
		return "Prismanta-Studio-" + v + "-windows-x64.zip"
	}
	return "Prismanta-G100D-" + v + ".zip"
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

// Bundle streams only distribution files, never local settings or developer tools.
func Bundle(mode, tag, dir, out, expectedFW string) error {
	if mode != "release" && mode != "rehearsal" {
		return invalid
	}
	isApp := tag == "studio-v"+Studio
	list := files
	v := Studio
	if !isApp {
		var ok bool
		v, ok = strings.CutPrefix(tag, "firmware-g100d-v")
		if !ok || !ValidFirmwareVersion(v) {
			return invalid
		}
		list = firmwareFiles
	}
	var fw string
	var image, stamp []byte
	if isApp && mode == "release" {
		u, err := Check("")
		if err != nil {
			return err
		}
		if u.Firmware.Version == "" {
			return fmt.Errorf("no published firmware")
		}
		data, err := u.Firmware.download()
		if err != nil {
			return err
		}
		// download already checked the manifest, image and version stamp.
		fw, image, stamp = u.Firmware.Version, data[File], data[File+".version"]
	} else {
		var err error
		if image, err = os.ReadFile(filepath.Join(dir, File)); err != nil {
			return err
		}
		fw = Firmware(image)
		if fw == "" || fw != expectedFW || !isApp && fw != v {
			return ErrImage
		}
		stamp = []byte(firmwareStamp(fw, image) + "\n")
	}
	if err := os.MkdirAll(out, 0700); err != nil {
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
	for _, name := range list {
		w, err := z.Create(name)
		if err != nil {
			return err
		}
		switch name {
		case File:
			_, err = w.Write(image)
		case File + ".version":
			_, err = w.Write(stamp)
		case "manifest.json":
			err = json.NewEncoder(w).Encode(packageManifest(tag, fw))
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
	archive := archiveName(v, isApp)
	dest := filepath.Join(out, archive)
	if err = os.Rename(tmp.Name(), dest); err != nil {
		return err
	}
	return os.WriteFile(dest+".sha256", fmt.Appendf(nil, "%x  %s\n", sum.Sum(nil), archive), 0600)
}
