package release

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Bundle streams only distribution files, never local settings or developer tools.
func Bundle(mode, tag, dir, out string) error {
	if mode != "release" && mode != "rehearsal" {
		return invalid
	}
	isApp := tag == "studio-v"+Studio
	list := files
	archive := "Prismanta-Studio-" + Studio + "-windows-x64.zip"
	if !isApp {
		v, ok := strings.CutPrefix(tag, "firmware-g100d-v")
		if !ok || version(v) == nil || strings.Contains(v, "-") {
			return invalid
		}
		list = files[3:]
		archive = "Prismanta-G100D-" + v + ".zip"
	} else if mode == "release" {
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
		for _, name := range []string{File, File + ".version"} {
			if err = os.WriteFile(filepath.Join(dir, name), data[name], 0600); err != nil {
				return err
			}
		}
	}
	b, err := os.ReadFile(filepath.Join(dir, File))
	if err != nil {
		return err
	}
	fw := Firmware(b)
	if fw == "" || !isApp && tag != "firmware-g100d-v"+fw {
		return ErrImage
	}
	stamp, err := os.ReadFile(filepath.Join(dir, File+".version"))
	if err != nil {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(string(stamp)), fmt.Sprintf("%s %x", fw, sha256.Sum256(b))) {
		return ErrImage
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
	for _, name := range list {
		w, err := z.Create(name)
		if err != nil {
			return err
		}
		if name == "manifest.json" {
			err = json.NewEncoder(w).Encode(map[string]string{"tag": tag, "camera": "DC-G100D", "stock": "1.5/MC3231", "layout": "PMS2", "firmware": fw})
		} else {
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
	if err = z.Close(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	dest := filepath.Join(out, archive)
	if err = os.Rename(tmp.Name(), dest); err != nil {
		return err
	}
	return os.WriteFile(dest+".sha256", fmt.Appendf(nil, "%x  %s\n", sum.Sum(nil), archive), 0600)
}
