package main

import (
	"encoding/binary"
	"hash/fnv"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/egoist/mygo/ui"
)

// Minimal fixture with one active film, no LUTs and a nondefault trigger.
// Never call the system volume detector in a Studio test.
func testCard(t *testing.T, a *studio) camera.Volume {
	t.Helper()
	v := camera.Volume{Root: t.TempDir(), Drive: "TEST", Serial: 54}
	dir := filepath.Join(v.Root, "PRISM")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	sum := func(b []byte) uint32 { h := fnv.New32a(); h.Write(b); return h.Sum32() }
	f := a.slots["Classic Neg"]
	data := f.Versions[0].Pack()
	id := sum(data) ^ 0x80000000
	put := binary.LittleEndian.PutUint32
	idx := make([]byte, 40)
	copy(idx, "PMI1")
	put(idx[4:], 1)
	put(idx[12:], id)
	idx[16], idx[17], idx[19] = 1, byte(f.Category), f.Family
	copy(idx[20:], data[8:28])
	put(idx[8:], sum(idx[12:]))
	settings := make([]byte, 36)
	copy(settings, "PMS2")
	put(settings[4:], 1)
	settings[18] = 9
	put(settings[24:], id)
	settings[28] = 85
	put(settings[8:], sum(settings[12:])^1)
	for name, b := range map[string][]byte{"FW.BIN": []byte("G100\x00PRISM:LIB3\x00"), "INDEX.PMI": idx, "USER1.DAT": settings} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return v
}

func TestSyncLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	a, err := newStudio(path)
	if err != nil {
		t.Fatal(err)
	}
	v := testCard(t, a)
	var attached atomic.Bool
	a.detect = func() (camera.Volume, error) {
		if !attached.Load() {
			return camera.Volume{}, camera.ErrMissing
		}
		return v, nil
	}
	a.page.Set(2)
	tt := ui.NewTester(a.view, 940, 640)
	click := testClick(t, tt, time.Second)
	wait := func(title string) {
		t.Helper()
		deadline := time.Now().Add(6 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			d := a.dialog.Peek()
			if d == nil && title == "" || d != nil && d.title == title {
				tt.Advance(time.Second)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("waiting for %q: %q", title, tt.Texts())
	}
	click("同步到相机")
	wait("连接相机")
	attached.Store(true)
	wait("与相机同步")
	click("写入相机")
	wait("替换相机设置？")
	click("返回差异列表")
	if _, err := os.Stat(filepath.Join(v.Root, "PRISM", "USER0.DAT")); !os.IsNotExist(err) {
		t.Fatal("unexpected write")
	}
	wait("与相机同步")
	click("采用相机设置")
	wait("")
	if a.pending() || len(a.selectedFilms()) != 1 || a.prefs.value().Key != "Fn2" {
		t.Fatal("camera settings not reflected")
	}
	click("LUMIX Lab")
	a.gallery.query.Set("Zell Am See")
	tt.Advance(time.Second)
	click("加入我的 LUT · Zell Am See")
	if lut := a.luts[a.lutIndex.Peek()].entry(); !lut.VLog || !lut.Adapted() {
		t.Fatal("missing automatic V-Log L input")
	}
	if !a.pending() {
		t.Fatal("missing change")
	}
	a.askToClose()
	tt.Advance(time.Second)
	click("保存并退出")
	if !a.closing {
		t.Fatal("did not close")
	}
	b, err := newStudio(path)
	if err != nil {
		t.Fatal(err)
	}
	if !b.pending() {
		t.Fatal("unsynced draft lost")
	}
	b.detect = a.detect
	tt.Close()
	tt = ui.NewTester(b.view, 940, 640)
	defer tt.Close()
	click = testClick(t, tt, time.Second)
	a = b
	a.prefs.press.Set(1 - a.prefs.press.Peek())
	a.askToClose()
	tt.Advance(time.Second)
	click("同步并退出")
	wait("与相机同步")
	click("写入相机")
	wait("")
	if a.pending() || !a.closing {
		t.Fatal("did not acknowledge sync")
	}
	reopened, err := newStudio(path)
	if err != nil || reopened.pending() {
		t.Fatal("acknowledgement not saved", err)
	}
}

func TestTemporaryClose(t *testing.T) {
	a, err := newStudio("")
	if err != nil {
		t.Fatal(err)
	}
	a.prefs.press.Set(1)
	tt := ui.NewTester(a.view, 940, 640)
	defer tt.Close()
	a.askToClose()
	tt.Advance(time.Second)
	if err := tt.Click("放弃更改"); err != nil || !a.closing {
		t.Fatal(err)
	}
}
