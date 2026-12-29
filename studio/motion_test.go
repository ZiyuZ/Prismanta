package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNavigationMotion(t *testing.T) {
	a, err := newStudio(filepath.Join(t.TempDir(), "shelf.json"))
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1100, 700)
	defer tt.Close()
	position := func() float32 {
		t.Helper()
		r, found := tt.Find("胶片库")
		if !found {
			t.Fatal("film panel missing")
		}
		return r.X
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("胶片模拟")
	start := position()
	tt.Advance(40 * time.Millisecond)
	halfway := position()
	tt.Advance(250 * time.Millisecond)
	end := position()
	if !(start > halfway && halfway > end) {
		t.Fatalf("panel movement %v → %v → %v", start, halfway, end)
	}

	// Reverse direction while still moving. Only the final page should take input.
	click("LUT 库")
	click("设备主页")
	click("胶片模拟")
	click("Acros 100")
	tt.Advance(300 * time.Millisecond)
	if a.page.Peek() != 1 || a.selected.Peek() != "Acros 100" || position() != end {
		t.Fatal("interrupted navigation lost the final selection")
	}

	click("左右对比")
	tt.Advance(40 * time.Millisecond)
	click("左右对比")
	click("左右对比")
	tt.Advance(300 * time.Millisecond)
	if !a.compare.Peek() || !tt.HasText("原图") {
		t.Fatal("original lost on rapid comparison toggle")
	}
	click("左右对比")
	tt.Advance(300 * time.Millisecond)
	if _, ok := tt.Find("对比分界线"); !ok {
		t.Fatal("wipe did not return")
	}

	// Reduced motion must stop translation even when opacity still animates.
	tt.SetReduceMotion(true)
	click("设备主页")
	click("胶片模拟")
	if x := position(); x != end {
		t.Fatalf("unexpected translation in reduced motion: %v vs %v", x, end)
	}
}

func TestPhotoWipe(t *testing.T) {
	a, err := newStudio("")
	if err != nil {
		t.Fatal(err)
	}
	a.lutTab.Set(myLUTsTab)
	tt := ui.NewTester(a.view, 1100, 700)
	defer tt.Close()
	toggle := func() {
		t.Helper()
		if err := tt.Click("左右对比"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
	}
	for _, page := range []int{1, 2} {
		a.page.Set(page)
		tt.Frame()
		tt.Advance(time.Second)
		r, ok := tt.Find("对比分界线")
		if !ok || r.W <= 0 || a.wipe.Peek() != 50 {
			t.Fatal("missing centered divider", page, r)
		}
		dest := r.Center()
		dest.X += r.W / 4
		tt.Drag(r.Center(), dest)
		if v := a.wipe.Peek(); v < 74 || v > 76 {
			t.Fatal("divider drag", page, v)
		}
		toggle()
		if _, ok := tt.Find("对比分界线"); ok || !tt.HasText("原图") {
			t.Fatal("split view", page)
		}
		toggle()
		r, ok = tt.Find("对比分界线")
		if !ok || a.wipe.Peek() < 74 {
			t.Fatal("lost divider position", page)
		}
		tt.ClickAt(r.Center())
		tt.Key(0, ui.KeyHome)
		if a.wipe.Peek() != 0 {
			t.Fatal("cannot reveal full effect")
		}
		tt.Key(0, ui.KeyEnd)
		if a.wipe.Peek() != 100 {
			t.Fatal("cannot reveal full original")
		}
		tt.ClickAt(r.Center())
	}
}
