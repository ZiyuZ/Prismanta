package main

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/egoist/mygo/ui"
)

func TestManageLUTs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shelf.json")
	a, err := newStudio(path)
	if err != nil {
		t.Fatal(err)
	}
	builtins := len(a.lutOrder.Peek())
	a.page.Set(2)
	tt := ui.NewTester(a.view, 960, 640)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: %v %q", label, err, tt.Texts())
		}
		tt.Advance(time.Second)
	}
	click("V-Log L")
	a.luts[0].strength.Set(45)
	click("Bleach bypass")
	if v := a.luts[a.lutIndex.Peek()].entry(); v.VLog || v.Strength != 100 {
		t.Fatal("LUTs share controls")
	}
	click("切换快捷列表 · Bleach bypass")
	if a.luts[1].quick.Peek() {
		t.Fatal("unpin failed")
	}
	click("快捷")
	if a.lutIndex.Peek() != 0 {
		t.Fatal("filtered out item selected")
	}
	one, ok := tt.Find("Teal & Orange")
	if !ok {
		t.Fatal("missing first quick LUT")
	}
	other, ok := tt.Find("Cool matte")
	if !ok {
		t.Fatal("missing second quick LUT")
	}
	tt.Drag(one.Center(), ui.Point{X: other.Center().X, Y: other.Center().Y + 10})
	tt.Advance(time.Second)
	if !slices.Equal(a.lutOrder.Peek()[:3], []int{2, 1, 0}) {
		t.Fatal(a.lutOrder.Peek())
	}
	click("自定义")
	if tt.HasText("加入快捷列表") {
		t.Fatal("stale controls when filtered list is empty")
	}
	click("分类")
	click("夜景")
	if !tt.HasText("Blue hour") || tt.HasText("Cool matte") {
		t.Fatal("night category filter", tt.Texts())
	}
	click("自定义")
	a.appendLUTs([]film.LUT{{Name: "Ocean", Quick: true, Strength: 80, Custom: &film.Source{Table: make([]byte, 2187)}}})
	tt.Advance(time.Second)
	click("Ocean")
	click("从库中移除")
	if len(a.lutOrder.Peek()) != builtins {
		t.Fatal("remove failed")
	}
	click("撤销")
	if len(a.lutOrder.Peek()) != builtins+1 {
		t.Fatal("undo failed")
	}
	click("同步到相机")
	click("保留在本机")
	restored, err := newStudio(path)
	if err != nil {
		t.Fatal(err)
	}
	items := restored.lutEntries()
	if len(items) != builtins+1 || items[0].Name != "Cool matte" || items[1].Quick || !items[2].VLog || items[2].Strength != 45 || items[builtins].Name != "Ocean" {
		t.Fatal("lost changes")
	}
	for _, v := range a.luts {
		v.quick.Set(false)
	}
	tt.Advance(time.Second)
	click("设备主页")
	click("选择快捷 LUT")
	if a.page.Peek() != 2 {
		t.Fatal("no return to LUTs")
	}
}
