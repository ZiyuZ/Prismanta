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
	CardState
	Target           Volume
	Version          string
	Update, Existing bool
	Preferences      film.Preferences
	detect           Detector
	image            []byte
	before           map[string][]byte
	prior            snapshot
	updates          map[uint32]film.Record
}

func capture(root *os.Root) (map[string][]byte, error) {
	files := map[string][]byte{}
	for name, maxSize := range map[string]int{
		"FW.BIN": release.MaxImageSize, "FW.BAK": release.MaxImageSize, "BOOT.CFG": 65536, "BOOT.RUN": 64, "UPD.REQ": 512,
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
	d := &Deployment{CardState: cardState(files), Target: v, Version: release.Firmware(image), before: files, image: bytes.Clone(image), detect: detect}
	if info, err := root.Lstat(updatePackageName); err == nil && info.Mode().IsRegular() {
		d.StagedPackage = true
	}
	if d.Version == "" {
		return nil, release.ErrImage
	}
	d.Existing = files["USER0.DAT"] != nil || files["USER1.DAT"] != nil
	if d.Corrupted && !d.Existing {
		return nil, ErrInstall
	}
	if d.Existing {
		s, err := snapshotFrom(files["INDEX.PMI"], files["USER0.DAT"], files["USER1.DAT"])
		if err != nil {
			return nil, err
		}
		idx, err := decodeIndex(s.index)
		if err != nil {
			return nil, err
		}
		if d.updates, err = catalogUpdates(idx); err != nil {
			return nil, err
		}
		d.prior = s
		d.Preferences = s.layout.prefs
	} else if files["INDEX.PMI"] != nil && d.Installed != "" {
		return nil, ErrInvalid
	}
	d.Update = d.LastBoot != "" && d.Existing && d.Installed != ""
	d.CanRollback = d.Existing && d.Backup != "" && !bytes.Equal(files["FW.BAK"], files["FW.BIN"]) &&
		checkImage(files["FW.BAK"], d.Preferences, d.Disabled, d.prior.layout.hasFilmFavorites()) == nil
	return d, nil
}

// Re-read the selected card after a file dialog without switching from a
// reader to an unrelated camera that was connected in the meantime.
func (d *Deployment) WithImage(image []byte) (*Deployment, error) {
	if d.detect == nil {
		return nil, ErrTarget
	}
	next, err := Prepare(d.detect, image)
	if err == nil && next.Target != d.Target {
		return nil, ErrTarget
	}
	return next, err
}

func config(p film.Preferences, old []byte) []byte {
	key := strings.ToLower(strings.ReplaceAll(p.Key, "MENU/SET", "menu"))
	press := "click"
	if p.Hold {
		press = "hold"
	}
	var text bytes.Buffer
	text.Grow(len(old) + 64)
	fmt.Fprintf(&text, "lang=%d\ntrigger=%s_%s\nauto_apply=%d\nhalf_shutter_exit=%d\n", flag(p.English), key, press, flag(p.RestoreLast), p.HalfMode())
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
	// Older loaders reserve only 16 bytes for this field. The CRC covers
	// the exact build, and BOOT.RUN records its full ID on successful boot.
	return fmt.Appendf(nil, "prism-update-v1\nversion=%s\nsize=%d\ncrc32=%08X\n", release.FirmwareBase(version), len(image), crc32.ChecksumIEEE(image))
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
	if d.Installed == "" && !d.Corrupted && d.Backup == "" {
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
	if err = root.Remove(archive + "/FW.BIN"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", errors.Join(err, root.Rename(archive, "PRISM"))
	}
	return archive, nil
}

// The old firmware can save its stale layout once more when closing the
// menu to reload. Publish a second, higher revision after the final index.
func (c catalog) deploymentRevisions(before []byte, l layout, settings []byte) ([]cardFile, error) {
	if l.revision == 0 || l.revision == ^uint32(0) {
		return nil, ErrInvalid
	}
	files, err := c.revisionFiles(before, l, settings)
	if err != nil {
		return nil, err
	}
	next := bytes.Clone(settings)
	l.revision++
	le.PutUint32(next[4:], l.revision)
	le.PutUint32(next[8:], checksum(next[12:])^l.revision)
	return append(files, cardFile{fmt.Sprintf("USER%d.DAT", l.revision%2), next}), nil
}

// A normal update refreshes known built-in LUTs without applying desktop edits.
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

func supportsVideo(image []byte) bool { return bytes.Contains(image, []byte("\x00PRISM:VIDEO1\x00")) }

func (l layout) hasFilmFavorites() bool {
	for _, r := range l.rows[:l.films] {
		if r[9]&1 != 0 {
			return true
		}
	}
	return false
}

func checkImage(image []byte, p film.Preferences, disabled, favorites bool) error {
	if favorites && !supportsFavorites(image) {
		return ErrFavorites
	}
	if p.VideoSettings() && !supportsVideo(image) || disabled && !supportsPause(image) {
		return ErrInstall
	}
	return nil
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
			revision, err = c.deploymentRevisions(d.prior.index, l, settings)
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
	} else if d.LUTUpdates() > 0 {
		c, changes, settings, err := d.refreshLUTs(dir)
		if err != nil {
			return saved, err
		}
		files, revision = c.resourceFiles(), changes
		// Only advance an already matching desktop baseline. A different
		// card, a camera-side edit or a pending local draft stays independent.
		if local.CameraStamp == stamp(d.Target, d.prior.index, d.prior.settings) {
			saved = local
			saved.CameraStamp = stamp(d.Target, c.index, settings)
		}
	}
	favorites := d.prior.layout.hasFilmFavorites()
	if !d.Existing || reset {
		favorites = local.HasFilmFavorites()
	}
	if err := checkImage(d.image, p, d.Disabled, favorites); err != nil {
		return saved, err
	}
	cfg := config(p, d.before["BOOT.CFG"])
	if backup {
		// A previous boot may refer to an older build, even at the same version.
		confirmedGood := !d.Pending && d.LastBoot == "ok" && d.BootVersion == d.Installed
		if old := d.before["FW.BIN"]; len(old) > 0 && !bytes.Equal(old, d.image) && confirmedGood {
			files = append(files, cardFile{"FW.BAK", old})
		}
		if old := d.before["BOOT.CFG"]; len(old) > 0 && !bytes.Equal(old, cfg) {
			files = append(files, cardFile{"BOOT.BAK", old})
		}
	}
	clearStickyBoot := d.NeedsRecovery() || d.LastBoot == "ok" && !bytes.Equal(d.before["FW.BIN"], d.image)
	extra := 3 // config, firmware, update request
	if clearStickyBoot {
		extra++
	}
	writer := cardWriter{dir: dir, report: report, progress: Progress{Total: len(files) + len(revision) + extra}}
	if err = writer.publish(files...); err != nil {
		return saved, err
	}
	if !reset && d.LUTUpdates() > 0 {
		for _, f := range files {
			if strings.HasSuffix(f.name, ".LUT") {
				if err := verifyFile(dir, f.name, f.data); err != nil {
					return saved, err
				}
			}
		}
	}
	if len(revision) > 0 {
		if err = checkSnapshot(dir, d.prior.index, d.prior.settings); err != nil {
			return saved, err
		}
	}
	if len(revision) > 0 || reset {
		revision = append(revision, cardFile{"BOOT.CFG", cfg})
	} else if err = writer.publish(cardFile{"BOOT.CFG", cfg}); err != nil {
		return saved, err
	}
	return saved, d.publishImage(&writer, d.image, d.Version, revision, clearStickyBoot)
}

func (d *Deployment) publishImage(writer *cardWriter, image []byte, version string, revision []cardFile, resetBoot bool) error {
	dir := writer.dir
	// Invalidate an old success before replacing the program. An interruption
	// must not leave a same-version candidate looking like a confirmed boot.
	if resetBoot && d.LastBoot == "ok" {
		if err := writer.publish(cardFile{"BOOT.RUN", []byte("updated\n")}); err != nil {
			return err
		}
		resetBoot = false
	}
	if d.Pending {
		if err := dir.Remove("UPD.REQ"); err != nil {
			return err
		}
	}
	if err := writer.publish(cardFile{"FW.BIN", image}); err != nil {
		return err
	}
	// Never advertise a firmware update until the published image matches.
	if err := verifyFile(dir, "FW.BIN", image); err != nil {
		return err
	}
	// Validate each index before publishing a layout that depends on it.
	for _, file := range revision {
		if err := writer.publish(file); err != nil {
			return err
		}
		if file.name != "BOOT.CFG" {
			if err := verifyFile(dir, file.name, file.data); err != nil {
				return err
			}
		}
	}
	if err := d.detect.check(d.Target); err != nil {
		return err
	}
	if resetBoot {
		if err := writer.publish(cardFile{"BOOT.RUN", []byte("updated\n")}); err != nil {
			return err
		}
	}
	return writer.publish(cardFile{"UPD.REQ", request(image, version)})
}
