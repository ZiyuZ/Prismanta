package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestWorkspace(t *testing.T) {
	a, err := newStudio("")
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1220, 760)
	key := func(k ui.Key) { tt.Key(ui.Cmd, k); tt.Advance(time.Second) }
	key(ui.Key2)
	if a.page.Peek() != 1 {
		t.Fatal("film shortcut")
	}
	d, ok := tt.Find("侧栏宽度")
	if !ok {
		t.Fatal("splitter missing")
	}
	dest := d.Center()
	dest.X += 65
	tt.Drag(d.Center(), dest)
	tt.Advance(time.Second)
	saved := a.paneWidth.Peek()
	if saved <= paneWidth {
		t.Fatal("dragging did not resize the library")
	}
	key(ui.KeyB)
	if !a.paneHidden.Peek() {
		t.Fatal("collapse shortcut")
	}
	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	key(ui.Key3)
	if err := tt.Click("我的 LUT"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.page.Peek() != 2 || a.paneHidden.Peek() || a.paneWidth.Peek() != saved {
		t.Fatal("splitter state lost")
	}

	d, ok = tt.Find("侧栏宽度")
	if !ok {
		t.Fatal("missing LUT pane divider")
	}
	tt.ClickAt(d.Center())
	tt.ClickCount(d.Center(), 2)
	tt.Frame()
	tt.Advance(time.Second)
	if a.paneWidth.Peek() != paneWidth {
		t.Fatalf("double click did not reset width: %v before %v after %v", d, saved, a.paneWidth.Peek())
	}
	tt.Resize(940, 640)
	key(ui.Key4)
	if a.page.Peek() != 3 {
		t.Fatal("preferences shortcut")
	}
	key(ui.Key1)
	if a.page.Peek() != 0 || !a.lastLUT {
		t.Fatal("lost LUT preview on home")
	}
	if err := tt.Click("EN"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	for _, name := range []string{"Preferences", "Install", "Sync with camera", "Close", "Compare", "Quick LUTs", "Camera preferences"} {
		r, ok := tt.Find(name)
		if !ok || r.X < 0 || r.X+r.W > 940 || r.Y+r.H > 640 {
			t.Fatalf("%s: %+v", name, r)
		}
	}
}

func TestAdjustmentKeys(t *testing.T) {
	v := ui.NewSignal(0.)
	tt := ui.NewTester(func() {
		ui.Column().Style(grow).Children(func() { slider("Tint", v, -12, 12, 1, &tintTrack) })
	}, 220, 68)
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyRight)
	if v.Peek() != 1 {
		t.Fatalf("one step: %v", v.Peek())
	}
	tt.Key(0, ui.KeyHome)
	if v.Peek() != -12 {
		t.Fatal("lower limit")
	}
	tt.Key(0, ui.KeyEnd)
	if v.Peek() != 12 {
		t.Fatal("upper limit")
	}
}
