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
	prior                        snapshot
}

func capture(root *os.Root) (map[string][]byte, error) {
	files := map[string][]byte{}
	for name, maxSize := range map[string]int{
		"FW.BIN": release.MaxImageSize, "BOOT.CFG": 65536, "BOOT.RUN": 64, "UPD.REQ": 512,
		"INDEX.PMI": maxIndexSize, "USER0.DAT": maxLayoutSize, "USER1.DAT": maxLayoutSize,
	} {
		b, err := read(root, "PRISM/"+name, maxSize)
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
	line, _, _ := bytes.Cut(files["UPD.REQ"], []byte("\n"))
	d.Pending = bytes.Equal(bytes.TrimSpace(line), []byte("prism-update-v1"))
	d.Existing = files["USER0.DAT"] != nil || files["USER1.DAT"] != nil
	if d.Existing {
		s, err := snapshotFrom(files["INDEX.PMI"], files["USER0.DAT"], files["USER1.DAT"])
		if err != nil {
			return nil, err
		}
		if _, err = decodeIndex(s.index); err != nil {
			return nil, err
		}
		d.prior = s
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
	var text bytes.Buffer
	text.Grow(len(old) + 64)
	fmt.Fprintf(&text, "lang=%d\ntrigger=%s_%s\nauto_apply=%d\nhalf_shutter_exit=%d\n", flag(p.English), key, press, flag(p.RestoreLast), flag(p.HalfExit))
	for line := range strings.SplitSeq(string(old), "\n") {
		k, _, _ := strings.Cut(line, "=")
		switch strings.TrimSpace(k) {
		case "lang", "trigger", "auto_apply", "half_shutter_exit", "":
			continue
		}
		text.WriteString(line)
		text.WriteByte('\n')
	}
	return text.Bytes()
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
	if d.Installed == "" {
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

// A normal update leaves the card's library and preferences untouched.
func (d *Deployment) Commit(local film.Shelf, backup bool, report func(Progress)) (film.Shelf, error) {
	return d.commit(local, false, backup, report)
}

// RestoreDefaults uses the bundled selection, never a saved or edited shelf.
func (d *Deployment) RestoreDefaults(english, backup bool, report func(Progress)) (film.Shelf, error) {
	defaults, err := film.Defaults(english)
	if err != nil {
		return film.Shelf{}, err
	}
	return d.commit(defaults, true, backup, report)
}

func (d *Deployment) commit(local film.Shelf, reset, backup bool, report func(Progress)) (film.Shelf, error) {
	var saved film.Shelf
	if release.Newer(d.Installed, d.Version) {
		return saved, ErrDowngrade
	}
	root, err := d.openUnchanged()
	if err != nil {
		return saved, err
	}
	defer root.Close()
	if err = root.Mkdir("PRISM", 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return saved, err
	}
	dir, err := root.OpenRoot("PRISM")
	if err != nil {
		return saved, err
	}
	defer dir.Close()
	var files, revision []cardFile
	p := d.Preferences
	if !d.Existing || reset {
		// Advance the slot revision without inheriting tuning or active selections.
		c, l, err := build(local, layout{revision: d.prior.layout.revision})
		if err != nil {
			return saved, err
		}
		settings := l.encode()
		if d.Existing {
			revision, err = c.revisionFiles(d.prior.index, l, settings)
			if err != nil {
				return saved, err
			}
			files = c.resourceFiles()
		} else {
			files = c.initialFiles(settings)
		}
		p = local.Preferences
		saved = local
		saved.CameraStamp = stamp(d.Target, c.index, settings)
		saved.Pending = false
	}
	cfg := config(p, d.before["BOOT.CFG"])
	if backup {
		if old := d.before["FW.BIN"]; len(old) > 0 && !bytes.Equal(old, d.image) {
			files = append(files, cardFile{"FW.BAK", old})
		}
		if old := d.before["BOOT.CFG"]; len(old) > 0 && !bytes.Equal(old, cfg) {
			files = append(files, cardFile{"BOOT.BAK", old})
		}
	}
	writer := cardWriter{dir: dir, report: report, progress: Progress{Total: len(files) + len(revision) + 3}} // config, firmware, update request
	if err = writer.publish(files...); err != nil {
		return saved, err
	}
	if reset && d.Existing {
		if err = checkSnapshot(dir, d.prior.index, d.prior.settings); err != nil {
			return saved, err
		}
	}
	if d.Pending {
		if err = dir.Remove("UPD.REQ"); err != nil {
			return saved, err
		}
	}
	if !reset {
		if err = writer.publish(cardFile{"BOOT.CFG", cfg}); err != nil {
			return saved, err
		}
	}
	if err = writer.publish(cardFile{"FW.BIN", d.image}); err != nil {
		return saved, err
	}
	// Never advertise a firmware update until the published image matches.
	if err = verifyFile(dir, "FW.BIN", d.image); err != nil {
		return saved, err
	}
	if reset {
		if err = writer.publish(append(revision, cardFile{"BOOT.CFG", cfg})...); err != nil {
			return saved, err
		}
	}
	if err = d.detect.check(d.Target); err != nil {
		return saved, err
	}
	return saved, writer.publish(cardFile{"UPD.REQ", request(d.image, d.Version)})
}
