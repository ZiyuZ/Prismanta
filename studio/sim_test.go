package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/simulator"
	"github.com/egoist/mygo/ui"
)

func TestSimulator(t *testing.T) {
	path := os.Getenv("PRISMANTA_TEST_DLL")
	if path == "" {
		t.Skip("set PRISMANTA_TEST_DLL to exercise the camera runtime")
	}
	e, err := simulator.LoadDLL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	a, err := newStudio("")
	if err != nil {
		t.Fatal(err)
	}
	v := &simWindow{engine: e, frame: ui.NewSignal[*ui.Bitmap](nil), slow: ui.NewSignal(false), linked: ui.NewSignal(true)}
	if err = a.mountPreview(v, false); err != nil {
		t.Fatal(err)
	}
	// Exercise the real firmware's category and cancel semantics.
	keys := func(events ...int) {
		for _, k := range events {
			e.Key(k)
		}
	}
	keys(5, 12, 3, 20)
	if e.MenuOpen() || e.Active() {
		t.Fatal("half press should close without an active grade")
	}
	keys(0, 4)
	if !e.Active() {
		t.Fatal("menu shortcut did not resume the film picker")
	}
	keys(9)
	for range 20 {
		keys(13)
	}
	if e.Active() {
		t.Fatal("strength did not reach zero")
	}
	keys(7)
	if !e.Active() {
		t.Fatal("cancel did not restore the grade")
	}
	keys(7)
	if !e.MenuOpen() || e.Active() {
		t.Fatal("back did not restore the previous film")
	}
	if err = a.mountPreview(v, false); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() { a.simView(v, false) }, 1190, 680)
	for _, key := range []ui.Key{ui.KeyEnter, ui.KeyRight, ui.KeyEscape, ui.KeySpace, ui.Key4} {
		tt.Key(0, key)
		tt.Frame()
	}
	a.lutTab.Set(1) // Preview My LUTs. Discover remembers the last editor.
	for _, page := range []int{1, 2} {
		a.page.Set(page)
		if err = a.mountPreview(v, true); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if tt.Image().At(300, 300) == tt.Image().At(450, 400) {
			t.Fatal("empty simulator viewport")
		}
		if dir := os.Getenv("PRISMANTA_SNAP_DIR"); dir != "" {
			if err := simulator.SavePNG(filepath.Join(dir, []string{"", "sim-films.png", "sim-luts.png"}[page]), tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	e.Touch(10, 10, 1)
	e.Touch(10, 10, 2)
	im, _ := e.Frame(0, 0, true)
	if len(im.Pix) != 960*640*4 {
		t.Fatal("wrong frame size")
	}
}
