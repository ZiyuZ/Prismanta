package camera

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDeployment(t *testing.T) {
	v, s, _ := setup(t)
	v.Root = t.TempDir()
	detections := 0
	detect := func() (Volume, error) { detections++; return v, nil }
	image := []byte("G100testPrismanta v0.1.9\x00PRISM:LIB3\x00")
	p, err := Prepare(detect, image)
	if err != nil || p.Update || p.Existing {
		t.Fatal(err)
	}
	var last Progress
	saved, err := p.Commit(s, true, func(p Progress) {
		if p.Done != last.Done+1 || p.Total <= 0 || last.Total != 0 && p.Total != last.Total {
			t.Fatal("invalid write progress", last, p)
		}
		last = p
	})
	if last.Total == 0 || last.Done != last.Total {
		t.Fatal("incomplete progress", last)
	}
	if err != nil {
		t.Fatal(err)
	}
	if detections > 3 {
		t.Fatalf("deployment enumerated volumes %d times", detections)
	}
	if _, err = Inspect(detect, saved); err != nil {
		t.Fatal(err)
	}
	path := func(name string) string { return filepath.Join(v.Root, "PRISM", name) }
	data, err := os.ReadFile(path("UPD.REQ"))
	if err != nil || !bytes.Equal(data, request(image, "0.1.9")) || !bytes.Contains(request([]byte("123456789"), "0.1.9"), []byte("CBF43926")) {
		t.Fatal(string(data), err)
	}
	if err = os.WriteFile(path("BOOT.RUN"), []byte("ok 0.1.9"), 0600); err != nil {
		t.Fatal(err)
	}
	older, err := Prepare(detect, []byte("G100testPrismanta v0.1.8\x00PRISM:LIB3\x00"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = older.Commit(s, true, nil); !errors.Is(err, ErrDowngrade) {
		t.Fatal("allowed a downgrade", err)
	}
	p, err = Prepare(detect, image)
	if err != nil || !p.Update || !p.Pending {
		t.Fatal(err)
	}
	if err = os.WriteFile(path("UPD.REQ"), []byte("done\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = p.Commit(s, true, nil); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
	p, err = Prepare(detect, image)
	if err != nil || p.Pending {
		t.Fatal(err)
	}
	s.Preferences.English = true
	if _, err = p.Commit(s, true, nil); err != nil {
		t.Fatal(err)
	}
	plan, err := Inspect(detect, saved)
	if err != nil || plan.Camera.Preferences.English || plan.Conflict {
		t.Fatal("update replaced layout", err)
	}
	replacement := bytes.Replace(image, []byte("0.1.9"), []byte("0.2.0"), 1)
	if next, err := p.WithImage(replacement); err != nil || next.Target != p.Target || next.Version != "0.2.0" {
		t.Fatal("new image must retain the selected card", err)
	}
	v.Serial++
	if _, err = p.WithImage(replacement); !errors.Is(err, ErrTarget) {
		t.Fatal("accepted a different card after selecting firmware", err)
	}
	if _, err = p.Commit(s, true, nil); !errors.Is(err, ErrTarget) {
		t.Fatal(err)
	}
}

func TestPublishStopsAtFirstFailure(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	// A directory at the destination makes the second rename fail.
	if err := dir.Mkdir("FW.BIN", 0700); err != nil {
		t.Fatal(err)
	}
	var got Progress
	w := cardWriter{dir: dir, progress: Progress{Total: 3}, report: func(p Progress) { got = p }}
	err = w.publish(cardFile{"INDEX.PMI", []byte("index")}, cardFile{"FW.BIN", []byte("image")}, cardFile{"UPD.REQ", []byte("request")})
	if err == nil || got.Done != 1 {
		t.Fatal("unexpected write result", got, err)
	}
	if _, err := dir.Stat("UPD.REQ"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("request published after failure", err)
	}
	if tmp, err := filepath.Glob(filepath.Join(dir.Name(), "*.tmp")); err != nil || len(tmp) != 0 {
		t.Fatal("temporary files after failure", tmp, err)
	}
}

func TestRemoveFirmware(t *testing.T) {
	v, _, _ := setup(t)
	detect := func() (Volume, error) { return v, nil }
	image := []byte("G100testPrismanta v0.1.9\x00PRISM:LIB3\x00")
	put := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(v.Root, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(v.Root, "DCIM"), 0700); err != nil {
		t.Fatal(err)
	}
	put("DCIM/photo.JPG", []byte("photo"))
	put("PRISM/FW.BIN", image)
	put("PRISM/BOOT.RUN", []byte("ok 0.1.9"))
	put("PRISM/custom.LUT", []byte("personal"))
	p, err := Prepare(detect, image)
	if err != nil || !p.Update {
		t.Fatal(err)
	}
	v.Serial++
	if _, err = p.RemoveFirmware(); !errors.Is(err, ErrTarget) {
		t.Fatal("changed volume", err)
	}
	v.Serial--
	put("PRISM/UPD.REQ", []byte("done\n"))
	if _, err = p.RemoveFirmware(); !errors.Is(err, ErrChanged) {
		t.Fatal("changed files", err)
	}
	p, err = Prepare(detect, image)
	if err != nil {
		t.Fatal(err)
	}
	backup, err := p.RemoveFirmware()
	if err != nil || backup == "" {
		t.Fatal(backup, err)
	}
	for _, path := range []string{"DCIM/photo.JPG", backup + "/custom.LUT", backup + "/USER1.DAT", backup + "/INDEX.PMI"} {
		if _, err = os.Stat(filepath.Join(v.Root, path)); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"PRISM", backup + "/FW.BIN"} {
		if _, err = os.Stat(filepath.Join(v.Root, path)); !os.IsNotExist(err) {
			t.Fatal(path, err)
		}
	}
	fresh, err := Prepare(detect, image)
	if err != nil || fresh.Update || fresh.Existing || fresh.Installed != "" || fresh.Pending {
		t.Fatal("not a fresh card", err)
	}
	if _, err = fresh.RemoveFirmware(); !errors.Is(err, ErrInstall) {
		t.Fatal("removed without installation", err)
	}
}
func TestInterruptedDeployment(t *testing.T) {
	v, s, _ := setup(t)
	v.Root = t.TempDir()
	detect := func() (Volume, error) {
		if _, err := os.Stat(filepath.Join(v.Root, "PRISM", "BOOT.CFG")); err == nil {
			return Volume{}, ErrMissing
		}
		return v, nil
	}
	p, err := Prepare(detect, []byte("G100testPrismanta v0.1.9\x00PRISM:LIB3\x00"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Commit(s, false, nil); !errors.Is(err, ErrMissing) {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(v.Root, "PRISM", "UPD.REQ")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("request before verification")
	}
}

func TestNoRequestForDamagedImage(t *testing.T) {
	v, shelf, _ := setup(t)
	v.Root = t.TempDir()
	p, err := Prepare(func() (Volume, error) { return v, nil }, []byte("G100testPrismanta v0.1.9\x00PRISM:LIB3\x00"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(v.Root, "PRISM")
	_, err = p.Commit(shelf, false, func(progress Progress) {
		if progress.Done == progress.Total-1 {
			if err := os.WriteFile(filepath.Join(dir, "FW.BIN"), []byte("damaged"), 0600); err != nil {
				t.Fatal(err)
			}
		}
	})
	if !errors.Is(err, ErrInvalid) {
		t.Fatal("expected failed firmware verification", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "UPD.REQ")); !os.IsNotExist(err) {
		t.Fatal("published request for damaged image")
	}
}

func TestRollbackBackupProtectionAndStickyClear(t *testing.T) {
	v, s, _ := setup(t)
	v.Root = t.TempDir()
	detect := func() (Volume, error) { return v, nil }
	v1 := []byte("G100testPrismanta v0.1.9\x00PRISM:LIB3\x00")
	v2 := []byte("G100testPrismanta v0.2.0\x00PRISM:LIB3\x00")
	v3 := []byte("G100testPrismanta v0.2.1\x00PRISM:LIB3\x00")
	path := func(name string) string { return filepath.Join(v.Root, "PRISM", name) }

	// Install v1 and confirm healthy boot.
	p, err := Prepare(detect, v1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Commit(s, true, nil); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path("BOOT.RUN"), []byte("ok 0.1.9\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path("UPD.REQ"), []byte("done\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// Update to v2: confirmed-good v1 must be saved to FW.BAK.
	p, err = Prepare(detect, v2)
	if err != nil || !p.Update {
		t.Fatal(err)
	}
	if _, err = p.Commit(s, true, nil); err != nil {
		t.Fatal(err)
	}
	bak, err := os.ReadFile(path("FW.BAK"))
	if err != nil || !bytes.Equal(bak, v1) {
		t.Fatalf("expected v1 in FW.BAK, got %q err=%v", bak, err)
	}

	// Simulate v2 failing and leaving sticky "failed" in BOOT.RUN.
	if err = os.WriteFile(path("BOOT.RUN"), []byte("failed\n"), 0600); err != nil {
		t.Fatal(err)
	}

	// Update to v3: known-good v1 in FW.BAK must NOT be overwritten by failed v2,
	// and sticky "failed" in BOOT.RUN must be cleared to "updated\n".
	p, err = Prepare(detect, v3)
	if err != nil || !p.Update {
		t.Fatal("failed card should still be recognized as updatable", err)
	}
	if _, err = p.Commit(s, true, nil); err != nil {
		t.Fatal(err)
	}
	bak, err = os.ReadFile(path("FW.BAK"))
	if err != nil || !bytes.Equal(bak, v1) {
		t.Fatalf("failed v2 overwrote known-good FW.BAK: got %q err=%v", bak, err)
	}
	run, err := os.ReadFile(path("BOOT.RUN"))
	if err != nil || string(run) != "updated\n" {
		t.Fatalf("expected BOOT.RUN reset to updated\\n, got %q err=%v", run, err)
	}
}

func TestManageCard(t *testing.T) {
	v, shelf, _ := setup(t)
	detect := func() (Volume, error) { return v, nil }
	path := func(name string) string { return filepath.Join(v.Root, "PRISM", name) }
	put := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(path(name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const backup = "G100testPrismanta v0.2.0\x00PRISM:LIB3\x00PRISM:BOOT1\x00"
	const image = "G100testPrismanta v0.2.1\x00PRISM:LIB3\x00PRISM:BOOT1\x00"
	put("FW.BAK", backup)
	put("FW.BIN", image)
	put("BOOT.RUN", "ok 0.2.0\n")
	next := []byte("G100testPrismanta v0.2.2\x00PRISM:LIB3\x00PRISM:BOOT1\x00")
	plan := func() *Deployment {
		t.Helper()
		d, err := Prepare(detect, next)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	if _, err := plan().Commit(shelf, true, nil); err != nil {
		t.Fatal(err)
	}
	if d := plan(); d.Backup != "0.2.0" || !d.CanRollback || !d.Pending {
		t.Fatal("stale boot replaced the backup", d.CardState)
	}
	put("BOOT.CFG", "Enabled = YES\r\n# keep\r\nenabled=off\r\n")
	d := plan()
	if !d.Disabled || !d.CanPause {
		t.Fatal(d.CardState)
	}
	v.Serial++
	if err := d.SetEnabled(true); !errors.Is(err, ErrTarget) {
		t.Fatal("changed card", err)
	}
	v.Serial--
	if err := d.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	if err := d.RollbackToBackup(); !errors.Is(err, ErrChanged) {
		t.Fatal("stale plan", err)
	}
	if err := plan().SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	d = plan()
	if !d.Disabled || d.LastBoot != "disabled" || string(d.before["BOOT.CFG"]) != "enabled=0\n# keep\r\n" {
		t.Fatal(d.CardState)
	}
	if err := d.RollbackToBackup(); err != nil {
		t.Fatal(err)
	}
	d = plan()
	if d.Installed != "0.2.0" || !d.Disabled || d.CanRollback || d.LastBoot != "updated" ||
		!bytes.Equal(d.before["UPD.REQ"], request([]byte(backup), "0.2.0")) {
		t.Fatal(d.CardState)
	}
	// Re-enabling from BOOT.RUN=disabled clears the disabled boot record, while
	// re-enabling when BOOT.RUN=failed preserves the sticky failure guard.
	put("BOOT.RUN", "disabled\n")
	if err := plan().SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	if d := plan(); d.Disabled || d.LastBoot != "updated" {
		t.Fatal("re-enable did not clear disabled boot record", d.CardState)
	}
	if err := plan().SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	put("BOOT.RUN", "failed\n")
	if err := plan().SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	if d := plan(); d.Disabled || d.LastBoot != "failed" {
		t.Fatal("re-enable cleared sticky failure", d.CardState)
	}
}

func TestCorruptedAndMissingProgramRecovery(t *testing.T) {
	v, shelf, _ := setup(t)
	detect := func() (Volume, error) { return v, nil }
	path := func(name string) string { return filepath.Join(v.Root, "PRISM", name) }
	const backup = "G100testPrismanta v0.2.0\x00PRISM:LIB3\x00PRISM:BOOT1\x00"
	next := []byte("G100testPrismanta v0.2.1\x00PRISM:LIB3\x00PRISM:BOOT1\x00")
	if err := os.WriteFile(path("FW.BAK"), []byte(backup), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path("FW.BIN"), []byte("corrupted-bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := Prepare(detect, next)
	if err != nil {
		t.Fatal("corrupted FW.BIN with existing library must stay recoverable:", err)
	}
	if !d.Corrupted || !d.NeedsRecovery() || !d.CanRollback {
		t.Fatal("unexpected recovery state", d.CardState)
	}
	if err := d.RollbackToBackup(); err != nil {
		t.Fatal(err)
	}
	d, err = Prepare(detect, next)
	if err != nil || d.Corrupted || d.Installed != "0.2.0" {
		t.Fatal("rollback did not repair corrupted FW.BIN", err, d.CardState)
	}
	// Missing FW.BIN with valid FW.BAK can still be removed cleanly.
	if err := os.Remove(path("FW.BIN")); err != nil {
		t.Fatal(err)
	}
	d, err = Prepare(detect, next)
	if err != nil || !d.CanRollback {
		t.Fatal("missing FW.BIN should allow backup rollback", err)
	}
	if _, err := d.Commit(shelf, true, nil); err != nil {
		t.Fatal("commit over missing FW.BIN failed:", err)
	}
	if err := os.Remove(path("FW.BIN")); err != nil {
		t.Fatal(err)
	}
	d, err = Prepare(detect, next)
	if err != nil {
		t.Fatal(err)
	}
	if archive, err := d.RemoveFirmware(); err != nil || archive == "" {
		t.Fatal("remove with missing FW.BIN failed:", archive, err)
	}
}
