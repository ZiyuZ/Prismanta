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
	if tt.HasText("原图") {
		t.Fatal("original did not leave")
	}

	// Reduced motion must stop translation even when opacity still animates.
	tt.SetReduceMotion(true)
	click("设备主页")
	click("胶片模拟")
	if x := position(); x != end {
		t.Fatalf("unexpected translation in reduced motion: %v vs %v", x, end)
	}
}
