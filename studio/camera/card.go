package camera

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/ZiyuZ/Prismanta/studio/internal/fileio"
	"github.com/ZiyuZ/Prismanta/studio/release"
)

// CardState describes this SD card only. The boot record may be from another body.
type CardState struct {
	Installed, Backup, LastBoot, BootVersion                           string
	Corrupted, Pending, Disabled, CanPause, CanRollback, StagedPackage bool
}

func supportsPause(image []byte) bool {
	return bytes.Contains(image, []byte("\x00PRISM:BOOT1\x00"))
}

func cardState(files map[string][]byte) CardState {
	image := files["FW.BIN"]
	line, _, _ := bytes.Cut(files["UPD.REQ"], []byte("\n"))
	c := CardState{
		Installed: release.Firmware(image), Backup: release.Firmware(files["FW.BAK"]),
		Pending:  bytes.Equal(bytes.TrimSpace(line), []byte("prism-update-v1")),
		CanPause: supportsPause(image),
	}
	c.Corrupted = image != nil && c.Installed == ""
	run := strings.TrimSpace(string(files["BOOT.RUN"]))
	switch run {
	case "ok", "safe", "skipped", "starting", "starting_bak", "failed", "disabled", "updated", "verify_fail", "ui_fail":
		c.LastBoot = run
	default:
		if kind, version, ok := strings.Cut(run, " "); ok && (kind == "ok" || kind == "ok_bak") && release.ValidFirmwareVersion(release.FirmwareBase(version)) {
			c.LastBoot, c.BootVersion = kind, version
		}
	}
	// Match the camera's 512-byte BOOT.CFG buffer and last valid setting.
	cfg := files["BOOT.CFG"]
	for line := range strings.SplitSeq(string(cfg[:min(len(cfg), 512)]), "\n") {
		key, value, _ := strings.Cut(line, "=")
		if strings.EqualFold(strings.TrimSpace(key), "enabled") {
			switch strings.ToLower(strings.TrimSpace(value)) {
			case "off", "0", "false", "no":
				c.Disabled = true
			case "on", "1", "true", "yes":
				c.Disabled = false
			}
		}
	}
	return c
}

func (c CardState) NeedsRecovery() bool {
	if c.Corrupted {
		return true
	}
	switch c.LastBoot {
	case "starting", "starting_bak", "failed", "verify_fail", "ui_fail", "ok_bak", "skipped":
		return true
	}
	return false
}

func (d *Deployment) SetEnabled(enabled bool) error {
	if !d.CanPause || d.Installed == "" {
		return ErrInstall
	}
	root, err := d.openUnchanged()
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.OpenRoot("PRISM")
	if err != nil {
		return err
	}
	defer dir.Close()
	var cfg bytes.Buffer
	fmt.Fprintf(&cfg, "enabled=%d\n", flag(enabled))
	for line := range strings.SplitAfterSeq(string(d.before["BOOT.CFG"]), "\n") {
		key, _, _ := strings.Cut(line, "=")
		if !strings.EqualFold(strings.TrimSpace(key), "enabled") {
			cfg.WriteString(line)
		}
	}
	if err := fileio.Publish(dir, "BOOT.CFG", cfg.Bytes()); err != nil {
		return err
	}
	if !enabled {
		return fileio.Publish(dir, "BOOT.RUN", []byte("disabled\n"))
	}
	if d.LastBoot == "disabled" {
		return fileio.Publish(dir, "BOOT.RUN", []byte("updated\n"))
	}
	return nil
}

// RollbackToBackup is the only explicit downgrade. Leave FW.BAK, the library
// and BOOT.CFG in place, including a user's temporary disable setting.
func (d *Deployment) RollbackToBackup() error {
	if !d.CanRollback {
		return ErrInstall
	}
	root, err := d.openUnchanged()
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.OpenRoot("PRISM")
	if err != nil {
		return err
	}
	defer dir.Close()
	return d.publishImage(&cardWriter{dir: dir}, d.before["FW.BAK"], d.Backup, nil, true)
}
