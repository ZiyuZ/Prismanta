package main

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/egoist/mygo/ui"
)

func TestChartNavigation(t *testing.T) {
	a, err := newStudio("")
	if err != nil {
		t.Fatal(err)
	}
	a.page.Set(2)
	tt := ui.NewTester(a.view, 960, 640)
	defer tt.Close()
	click := testClick(t, tt, time.Second)
	tt.Advance(time.Second)
	g := a.gallery
	if a.lutTab.Peek() != discoverTab || g.overview.MaxY() <= 0 {
		t.Fatal("charts not scrollable on a small window")
	}
	g.overview.ScrollTo(0, 120)
	tt.Advance(time.Second)
	click("预览 · Daydream")
	click("返回列表")
	if g.overview.Y() != 120 {
		t.Fatal("preview lost chart position", g.overview.Y())
	}
	g.overview.ScrollTo(0, 0)
	tt.Advance(time.Second)
	before := slices.Clone(a.lutOrder.Peek())
	click("综合周榜")
	g.search.Set("Zell Am See")
	tt.Advance(time.Second)
	click("加入 1 项")
	if len(a.lutOrder.Peek()) != len(before)+1 || a.luts[a.lutIndex.Peek()].source.Name != "Zell Am See" {
		t.Fatal("added LUTs outside the filtered chart")
	}
	click("撤销")
	if !slices.Equal(before, a.lutOrder.Peek()) {
		t.Fatal("undo did not restore the shelf")
	}
	click("全部 LUT")
	g.query.Set("Ontario")
	g.order.Set(1)
	tt.Advance(time.Second)
	click("发现")
	if g.search.Peek() != "Zell Am See" || !tt.HasText("综合周榜 · 全球") {
		t.Fatal("gallery changed chart filters")
	}
	click("返回发现")
	click("全部 LUT")
	if g.query.Peek() != "Ontario" || g.order.Peek() != 1 {
		t.Fatal("lost gallery filters")
	}
}

func TestManageLUTs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shelf.json")
	a, err := newStudio(path)
	if err != nil {
		t.Fatal(err)
	}
	builtins := len(a.lutOrder.Peek())
	a.page.Set(2)
	tt := ui.NewTester(a.view, 960, 640)
	defer tt.Close()
	click := testClick(t, tt, time.Second)
	click("我的 LUT")
	a.luts[0].strength.Set(45)
	click("Everything Golden")
	if v := a.luts[a.lutIndex.Peek()].entry(); v.VLog || v.Strength != 100 {
		t.Fatal("LUTs share controls")
	}
	click("切换快捷列表 · Everything Golden")
	if a.luts[1].quick.Peek() {
		t.Fatal("unpin failed")
	}
	click("快捷")
	if a.lutIndex.Peek() != 0 {
		t.Fatal("filtered out item selected")
	}
	one, ok := tt.Find("Daydream")
	if !ok {
		t.Fatal("missing first quick LUT")
	}
	other, ok := tt.Find("SnowGlow")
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
	if len(items) != builtins+1 || items[0].Name != "SnowGlow" || items[1].Quick || items[2].Base != "VLOG" || items[2].Strength != 45 || items[builtins].Name != "Ocean" {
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
