package camera

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ZiyuZ/Prismanta/studio/film"
)

func TestDescriptor(t *testing.T) {
	data := make([]byte, 72)
	le.PutUint32(data[28:], 7)
	le.PutUint32(data[12:], 36)
	le.PutUint32(data[16:], 48)
	copy(data[36:], "MATSHITA ")
	copy(data[48:], "DC-G100D")
	if !cameraDescriptor(data) {
		t.Fatal("camera rejected")
	}
	for _, off := range []int{12, 16, 28, 36, 48} {
		bad := append([]byte(nil), data...)
		bad[off] = 0xff
		if cameraDescriptor(bad) {
			t.Fatal("invalid descriptor", off)
		}
	}
}

func setup(t *testing.T) (Volume, film.Shelf, layout) {
	t.Helper()
	shelf, err := film.Defaults(false)
	if err != nil {
		t.Fatal(err)
	}
	for i := range shelf.Films {
		shelf.Films[i].Excluded = i >= 4
	}
	shelf.LUTs = shelf.LUTs[:2]
	v := Volume{Root: t.TempDir(), Serial: 10, Drive: "TEST"}
	dir := filepath.Join(v.Root, "PRISM")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	c, l, err := build(shelf, layout{})
	if err != nil {
		t.Fatal(err)
	}
	l.active = l.rows[0].id()
	l.last = l.rows[l.films].id()
	l.rows[0][8] = 3
	l.rows[0][10] = 0xc0
	l.rows[0][11] = 2
	for name, b := range map[string][]byte{"FW.BIN": []byte("G100\x00PRISM:LIB3\x00PRISM:VIDEO1\x00"), "INDEX.PMI": c.index, "USER1.DAT": l.encode()} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return v, shelf, l
}

func TestCameraSync(t *testing.T) {
	v, s, l := setup(t)
	detections := 0
	detect := func() (Volume, error) { detections++; return v, nil }
	s.Films[0], s.Films[1] = s.Films[1], s.Films[0]
	s.Films[0].Version = 2
	s.Films[1].Tune.Shadows = -3
	s.Films[2].Excluded = true
	s.Preferences = film.Preferences{Key: "Fn2", Hold: true, English: true, UpdateMode: film.Auto, HalfExit: true, SeparateVideo: true, ExtendedRecording: true, OpenGate: true, SynchroScan: true, ShutterHz10: 599}
	s.LUTs[0].Strength = 55
	s.LUTs[0].Grain = 2
	s.LUTs[0].Diffusion = 3
	s.LUTs[0].Halation = 2
	s.LUTs[0].Shadows = -2
	s.LUTs[0].VLog = true
	s.LUTs[0].Quick = false
	s.LUTs = append(s.LUTs, film.LUT{Name: "Ocean", Custom: &film.Source{Table: make([]byte, 2187), Group: 11}, Quick: true, Strength: 90})
	p, err := Inspect(detect, s)
	if err != nil || !p.Conflict {
		t.Fatal(err)
	}
	saved, err := p.Commit()
	if err != nil {
		t.Fatal(err)
	}
	if detections > 3 {
		t.Fatalf("sync enumerated volumes %d times", detections)
	}
	if saved.CameraStamp == "" || saved.Pending {
		t.Fatal("missing acknowledgement")
	}
	again, err := Inspect(detect, saved)
	if err != nil || again.Conflict {
		t.Fatal(err)
	}
	cur := again.before.layout
	if cur.revision != 2 || cur.active != l.active || cur.last != cur.rows[cur.films].id() || cur.rows[1][8] != 3 || cur.rows[1][10] != 0xc5 || cur.rows[1][11] != 2 {
		t.Fatal("lost camera effects, cursor or revision")
	}
	if again.before.settings[18] != 9 || again.before.settings[22] != 2 || again.before.settings[23] != 0 || cur.videoActive != cur.active || cur.videoLast != cur.last || cur.rows[1][17] != 5 {
		t.Fatal("bad PMS2 header")
	}
	from, err := again.Read()
	// An existing override on the camera must become visible when importing.
	s.Films[1].Grain = 4
	s.Films[1].Tune.Diffusion = 4
	s.Films[1].Tune.Halation = 3
	if err != nil || from.Preferences != s.Preferences || from.Films[0] != s.Films[0] || from.Films[1] != s.Films[1] || from.LUTs[0] != s.LUTs[0] {
		t.Fatal("settings mismatch", err)
	}
	if _, err = p.Commit(); !errors.Is(err, ErrChanged) {
		t.Fatal("accepted stale plan", err)
	}
}

func TestRefreshCatalog(t *testing.T) {
	v, old, _ := setup(t)
	old.LUTs = film.AllLUTs.Select(old.LUTs)[:11]
	old.LUTs[0], old.LUTs[8] = old.LUTs[8], old.LUTs[0]
	old.LUTs[0].Quick, old.LUTs[0].Strength = true, 73
	for i := range old.Films {
		old.Films[i].Excluded = i >= 16
	}
	c, l, err := build(old, layout{})
	if err != nil {
		t.Fatal(err)
	}
	// The old index classified Classic Neg as Digital. Resource IDs stay stable.
	c.index[12+5] = 6
	c.finish()
	for name, data := range map[string][]byte{"INDEX.PMI": c.index, "USER1.DAT": l.encode()} {
		if err := os.WriteFile(filepath.Join(v.Root, "PRISM", name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "shelf.json")
	if err := film.Save(path, old); err != nil {
		t.Fatal(err)
	}
	films, err := film.Library()
	if err != nil {
		t.Fatal(err)
	}
	local, err := film.Load(path, films, false)
	if err != nil {
		t.Fatal(err)
	}
	detect := func() (Volume, error) { return v, nil }
	p, err := Inspect(detect, local)
	if err != nil {
		t.Fatal(err)
	}
	if p.CameraLUTCount() != 11 || len(local.LUTs) != 11 || !slices.Equal(local.LUTs[:11], old.LUTs) {
		t.Fatal("lost saved LUTs")
	}
	saved, err := p.Commit()
	if err != nil {
		t.Fatal(err)
	}
	p, err = Inspect(detect, saved)
	if err != nil {
		t.Fatal(err)
	}
	if p.before.index[12+5] != 1 || p.before.layout.films != 16 || p.CameraLUTCount() != 11 || !slices.Equal(p.Camera.LUTs, local.LUTs) {
		t.Fatal("catalog refresh changed the selection or missed a category update")
	}
}

func TestRejectChangesBeforeWrite(t *testing.T) {
	v, s, _ := setup(t)
	detect := func() (Volume, error) { return v, nil }
	p, err := Inspect(detect, s)
	if err != nil {
		t.Fatal(err)
	}
	v.Serial++
	if _, err = p.Commit(); !errors.Is(err, ErrTarget) {
		t.Fatal("accepted another volume", err)
	}
	v.ReadOnly = true
	p, err = Inspect(detect, s)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Commit(); !errors.Is(err, ErrReadOnly) {
		t.Fatal("accepted read-only", err)
	}
	if _, err := os.Stat(filepath.Join(v.Root, "PRISM", "USER0.DAT")); !os.IsNotExist(err) {
		t.Fatal("wrote settings")
	}
}

func TestDisconnectedAfterWrite(t *testing.T) {
	v, s, _ := setup(t)
	detect := func() (Volume, error) {
		if _, err := os.Stat(filepath.Join(v.Root, "PRISM", "SWATCH.PMI")); err == nil {
			return Volume{}, ErrMissing
		}
		return v, nil
	}
	p, err := Inspect(detect, s)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := p.Commit()
	if !errors.Is(err, ErrMissing) || saved.CameraStamp != "" {
		t.Fatal("reported success after disconnect", err)
	}
}

func TestAllFilms(t *testing.T) {
	_, s, _ := setup(t)
	s.LUTs = film.AllLUTs.Select(s.LUTs)
	for i := range s.Films {
		s.Films[i].Excluded = false
	}
	films, err := film.Library()
	if err != nil {
		t.Fatal(err)
	}
	resources := len(s.LUTs)
	for _, f := range films {
		resources += len(f.Versions)
	}
	c, l, err := build(s, layout{})
	if err != nil || l.films != len(films) || len(c.resources) != resources {
		t.Fatal(len(c.resources), l.films, err)
	}
	idx, err := decodeIndex(c.index)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readShelf(s, idx, l, nil); err != nil {
		t.Fatal(err)
	}
}
