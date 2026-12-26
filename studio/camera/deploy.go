package camera

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"maps"
	"os"
	"strings"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/release"
)

// A boot record distinguishes an update from a card staged before activation.
// It does not prove the camera is currently running Prismanta.
var ErrDowngrade = errors.New("newer firmware on card")

type Deployment struct {
	Target                       Volume
	Version, Installed, LastBoot string
	Update, Existing, Pending    bool
	Preferences                  film.Preferences
	detect                       Detector
	image                        []byte
	before                       map[string][]byte
}

func capture(root *os.Root) (map[string][]byte, error) {
	files := map[string][]byte{}
	for name, limit := range map[string]int{"FW.BIN": 0x70000, "BOOT.CFG": 65536, "BOOT.RUN": 64, "UPD.REQ": 512, "INDEX.PMI": 12 + 28*limit, "USER0.DAT": 24 + 12*limit, "USER1.DAT": 24 + 12*limit} {
		b, err := read(root, "PRISM/"+name, limit)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		files[name] = b
	}
	return files, nil
}
func Prepare(detect Detector, image []byte) (*Deployment, error) {
	v, err := detect()
	if err != nil {
		return nil, err
	}
	if v.ReadOnly {
		return nil, ErrReadOnly
	}
	root, err := os.OpenRoot(v.Root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	files, err := capture(root)
	if err != nil {
		return nil, err
	}
	d := &Deployment{Target: v, Version: release.Firmware(image), Installed: release.Firmware(files["FW.BIN"]), LastBoot: strings.TrimSpace(string(files["BOOT.RUN"])), before: files, image: bytes.Clone(image), detect: detect}
	if d.Version == "" {
		return nil, release.ErrImage
	}
	if _, ok := files["FW.BIN"]; ok && d.Installed == "" {
		return nil, ErrInstall
	}
	d.Pending = bytes.Equal(bytes.TrimSpace(bytes.SplitN(files["UPD.REQ"], []byte("\n"), 2)[0]), []byte("prism-update-v1"))
	d.Existing = files["USER0.DAT"] != nil || files["USER1.DAT"] != nil
	if d.Existing {
		s, err := snapshotFrom(files["INDEX.PMI"], files["USER0.DAT"], files["USER1.DAT"])
		if err != nil {
			return nil, err
		}
		if _, err = decodeIndex(s.index); err != nil {
			return nil, err
		}
		d.Preferences = s.layout.prefs
	} else if files["INDEX.PMI"] != nil && d.Installed != "" {
		return nil, ErrInvalid
	}
	switch d.LastBoot {
	case "ok", "safe", "skipped", "starting", "verify_fail", "ui_fail":
		d.Update = true
	default:
		if v, ok := strings.CutPrefix(d.LastBoot, "ok "); ok {
			d.Update = release.ValidFirmwareVersion(v)
		}
	}
	d.Update = d.Update && d.Existing && d.Installed != ""
	return d, nil
}

func config(p film.Preferences, old []byte) []byte {
	key := strings.ToLower(strings.ReplaceAll(p.Key, "MENU/SET", "menu"))
	press := "click"
	if p.Hold {
		press = "hold"
	}
	text := fmt.Sprintf("lang=%d\ntrigger=%s_%s\nauto_apply=%d\nhalf_shutter_exit=%d\n", flag(p.English), key, press, flag(p.RestoreLast), flag(p.HalfExit))
	for line := range strings.SplitSeq(string(old), "\n") {
		k, _, _ := strings.Cut(line, "=")
		switch strings.TrimSpace(k) {
		case "lang", "trigger", "auto_apply", "half_shutter_exit", "":
			continue
		}
		text += line + "\n"
	}
	return []byte(text)
}
func request(image []byte, version string) []byte {
	return fmt.Appendf(nil, "prism-update-v1\nversion=%s\nsize=%d\ncrc32=%08X\n", version, len(image), crc32.ChecksumIEEE(image))
}

// Bind both operations to the volume and file snapshot shown at confirmation.
func (d *Deployment) openUnchanged() (*os.Root, error) {
	if err := d.detect.check(d.Target); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(d.Target.Root)
	if err != nil {
		return nil, err
	}
	files, err := capture(root)
	if err == nil && !maps.EqualFunc(files, d.before, bytes.Equal) {
		err = ErrChanged
	}
	if err != nil {
		root.Close()
		return nil, err
	}
	return root, nil
}

// RemoveFirmware retires the active directory in one rename. Preserve the
// library, user settings, backups and any other files without a recursive delete.
func (d *Deployment) RemoveFirmware() (string, error) {
	if d.Installed == "" || d.before["FW.BIN"] == nil {
		return "", ErrInstall
	}
	root, err := d.openUnchanged()
	if err != nil {
		return "", err
	}
	defer root.Close()
	info, err := root.Lstat("PRISM")
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", ErrTarget
	}
	archive := "PRISM-backup-" + time.Now().Format("20060102-150405")
	if _, err = root.Lstat(archive); !errors.Is(err, os.ErrNotExist) {
		if err == nil {
			err = os.ErrExist
		}
		return "", err
	}
	if err = root.Rename("PRISM", archive); err != nil {
		return "", err
	}
	if err = root.Remove(archive + "/FW.BIN"); err != nil {
		return "", errors.Join(err, root.Rename(archive, "PRISM"))
	}
	return archive, nil
}

// Existing user layouts are never replaced during a firmware deployment.
// Library changes always go through the separate sync conflict prompt.
func (d *Deployment) Commit(local film.Shelf, backup bool) (film.Shelf, error) {
	return d.CommitWithProgress(local, backup, nil)
}

// Report files after flushing, closing and publishing them.
func (d *Deployment) CommitWithProgress(local film.Shelf, backup bool, report func(Progress)) (film.Shelf, error) {
	var saved film.Shelf
	if release.Newer(d.Installed, d.Version) {
		return saved, ErrDowngrade
	}
	root, err := d.openUnchanged()
	if err != nil {
		return saved, err
	}
	defer root.Close()
	files := d.before
	if err = root.Mkdir("PRISM", 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return saved, err
	}
	dir, err := root.OpenRoot("PRISM")
	if err != nil {
		return saved, err
	}
	defer dir.Close()
	p := d.Preferences
	if !d.Existing {
		p = local.Preferences
	}
	cfg := config(p, files["BOOT.CFG"])
	backups := map[string][]byte{}
	if backup {
		for name, bak := range map[string]string{"FW.BIN": "FW.BAK", "BOOT.CFG": "BOOT.BAK"} {
			if prev := files[name]; len(prev) > 0 && !bytes.Equal(prev, d.image) && !bytes.Equal(prev, cfg) {
				backups[bak] = prev
			}
		}
	}
	progress := Progress{Total: len(backups) + 3} // config, firmware, update request
	write := func(name string, data []byte) error {
		if err := replace(dir, name, data); err != nil {
			return err
		}
		progress.Done++
		if report != nil {
			report(progress)
		}
		return nil
	}
	if !d.Existing {
		c, l, err := build(local, layout{})
		if err != nil {
			return saved, err
		}
		progress.Total += len(c.resources) + 3
		for id, data := range c.resources {
			if err = write(lutName(id), data); err != nil {
				return saved, err
			}
		}
		layout := l.encode()
		for _, item := range []struct {
			name string
			b    []byte
		}{{"SWATCH.PMI", c.swatches}, {"INDEX.PMI", c.index}, {"USER1.DAT", layout}} {
			if err = write(item.name, item.b); err != nil {
				return saved, err
			}
		}
		saved = local
		saved.CameraStamp = stamp(d.Target, c.index, layout)
		saved.Pending = false
	}
	for name, data := range backups {
		if err = write(name, data); err != nil {
			return saved, err
		}
	}
	if d.Pending {
		if err = dir.Remove("UPD.REQ"); err != nil {
			return saved, err
		}
	}
	if err = write("BOOT.CFG", cfg); err != nil {
		return saved, err
	}
	if err = write("FW.BIN", d.image); err != nil {
		return saved, err
	}
	// Never advertise a firmware update until the published image matches.
	if err = verifyFile(dir, "FW.BIN", d.image); err != nil {
		return saved, err
	}
	if err = d.detect.check(d.Target); err != nil {
		return saved, err
	}
	if err = write("UPD.REQ", request(d.image, d.Version)); err != nil {
		return saved, err
	}
	return saved, nil
}
