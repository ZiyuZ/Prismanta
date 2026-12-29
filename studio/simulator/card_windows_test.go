package simulator

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/film"
)

func testEngine(t *testing.T) *Engine {
	t.Helper()
	path := os.Getenv("PRISMANTA_TEST_DLL")
	if path == "" {
		t.Skip("requires simulator")
	}
	e, err := LoadDLL(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e
}

// Both Studio and the camera's C loader must accept the replacement index.
func TestRestoreDefaultsOnCard(t *testing.T) {
	e := testEngine(t)
	v := camera.Volume{Root: t.TempDir(), Drive: "TEST", Serial: 42}
	detect := func() (camera.Volume, error) { return v, nil }
	image := []byte("G100testPrismanta v0.3.0\x00PRISM:LIB3\x00PRISM:VIDEO1\x00")
	shelf, err := film.Defaults(false)
	if err != nil {
		t.Fatal(err)
	}
	shelf.LUTs = film.AllLUTs.Select(shelf.LUTs)
	// A previous quick LUT is absent from the replacement index.
	shelf.LUTs[len(shelf.LUTs)-1].Quick = true
	for i := range shelf.Films {
		shelf.Films[i].Excluded = i > 5
	}
	d, err := camera.Prepare(detect, image)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.Commit(shelf, true, nil); err != nil {
		t.Fatal(err)
	}
	old, index, err := camera.Preview(shelf, "", -1)
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Mount(old, index, 0); err != nil {
		t.Fatal(err)
	}
	for pass := range 2 {
		d, err = camera.Prepare(detect, image)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := d.RestoreDefaults(false, true, nil)
		if err != nil {
			t.Fatal(err)
		}
		p, err := camera.Inspect(detect, saved)
		if err != nil {
			t.Fatal(err)
		}
		if p.Conflict || !p.Camera.Equal(saved) {
			t.Fatal("card did not round-trip the restored shelf")
		}
		card := map[string][]byte{}
		dir := filepath.Join(v.Root, "PRISM")
		for _, name := range []string{"INDEX.PMI", "USER0.DAT", "USER1.DAT", "SWATCH.PMI"} {
			card[name], err = os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
		}
		if pass == 0 {
			if binary.LittleEndian.Uint32(card["USER0.DAT"][4:]) != 2 || binary.LittleEndian.Uint32(card["USER1.DAT"][4:]) != 3 {
				t.Fatal("both reset revisions must supersede the old card")
			}
			// Studio wrote new settings while the previous firmware was running.
			for name, data := range card {
				old[name] = data
			}
			e.Key(5)  // enter films
			e.Key(14) // select a film
			e.Key(5)  // close, committing the on-body adjustment
			for _, slot := range []string{"USER0.DAT", "USER1.DAT"} {
				if !bytes.Equal(old[slot], card[slot]) {
					t.Fatalf("stale menu overwrote %s", slot)
				}
			}
		}
		if err = e.Mount(card, -1, 0); err != nil {
			t.Fatal(err)
		}
	}
}

// Exercise Studio's real NLUT and PMS2 encoding through the simulated body.
func TestVLogCard(t *testing.T) {
	e := testEngine(t)
	var err error
	for _, name := range []string{"body_style_set", "body_style_get"} {
		e.proc[name], err = e.dll.FindProc("prismanta_sim_" + name)
		if err != nil {
			t.Fatal(err)
		}
	}
	shelf, err := film.Defaults(false)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(shelf.LUTs, func(v film.LUT) bool { return v.Quick && v.VLog })
	if i < 0 {
		t.Fatal("no featured V-Log shortcut")
	}
	e.call("body_style_set", 0x0207) // custom slot with a Natural base
	for _, tc := range []struct {
		mode film.BodyStyle
		want int
	}{
		{film.StyleAuto, 0x0e0e},
		{film.StyleKeep, 0x0207},
		{film.StyleVLog, 0x0e0e},
		{film.StyleStandard, 0},
		{film.StyleKeep, 0x0207},
	} {
		shelf.LUTs[i].BodyStyle = tc.mode
		card, index, err := camera.Preview(shelf, "", i)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Mount(card, index, 1); err != nil {
			t.Fatal(err)
		}
		frame, _ := e.Frame(0, 0, false)
		if tc.mode == film.StyleAuto {
			if e.NoticeDuration() <= 0 {
				t.Fatal("missing automatic V-Log L notice")
			}
			if dir := os.Getenv("PRISMANTA_SNAP_DIR"); dir != "" {
				if err := SavePNG(filepath.Join(dir, "featured-vlog.png"), frame); err != nil {
					t.Fatal(err)
				}
			}
		}
		if got := e.call("body_style_get"); got != tc.want {
			t.Fatalf("mode %d: body style %#x, want %#x", tc.mode, got, tc.want)
		}
	}
}
