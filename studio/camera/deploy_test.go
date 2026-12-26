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
	v.Serial++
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
