package simulator

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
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
