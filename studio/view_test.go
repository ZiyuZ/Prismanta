package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/simulator"
	"github.com/egoist/mygo/ui"
)

func TestScreenshots(t *testing.T) {
	if os.Getenv("PRISMANTA_SNAP_DIR") == "" {
		t.Skip("run just snap to capture screenshots")
	}
	t.Run("title", captureTitle)
	t.Run("readme", captureReadme)
	t.Run("wizard", captureWizard)
	t.Run("studio", captureStudio)
}

func captureTitle(t *testing.T) {
	a, err := newStudio("")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []lang{false, true} {
		tt := ui.NewTester(func() { a.titleBar(l) }, 940, 44)
		tt.Frame()
		defer tt.Close()
		saveFrame(t, tt, l.t("temporary-zh", "temporary-en"))
	}
}

func testClick(t *testing.T, tt *ui.Tester, delay time.Duration) func(string) {
	return func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		tt.Advance(delay)
	}
}

func saveView(t *testing.T, tt *ui.Tester, file string) {
	t.Helper()
	tt.Frame()
	tt.Advance(time.Second)
	saveFrame(t, tt, file)
}

func saveFrame(t *testing.T, tt *ui.Tester, file string) {
	t.Helper()
	dir := os.Getenv("PRISMANTA_SNAP_DIR")
	if err := simulator.SavePNG(filepath.Join(dir, file+".png"), tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func firmwareVersion(t *testing.T) string {
	t.Helper()
	header, err := os.ReadFile("../firmware/core/include/prismanta_core.h")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^#define PRISMANTA_FIRMWARE_VERSION "([^"]+)"`).FindSubmatch(header)
	if match == nil {
		t.Fatal("missing firmware version")
	}
	return string(match[1])
}

// Capture the actual home view and camera LCD without a connected device.
func captureReadme(t *testing.T) {
	dir := os.Getenv("PRISMANTA_SNAP_DIR")
	version := firmwareVersion(t)
	for _, l := range []lang{false, true} {
		code := l.t("zh", "en")
		a, err := openStudio(filepath.Join(t.TempDir(), "shelf.json"), bool(l))
		if err != nil {
			t.Fatal(err)
		}
		a.firmware.Set(version)
		for i, theme := range []string{"light", "dark"} {
			dark := i == 1
			a.settings.Dark = &dark
			tt := ui.NewTester(a.view, 1220, 760)
			saveView(t, tt, "studio-"+code+"-"+theme)
			a.page.Set(2)
			tt.Resize(1220, 940)
			saveView(t, tt, "discover-"+code+"-"+theme)
			a.page.Set(0)
			tt.Resize(1220, 760)
			a.openInstaller()
			saveView(t, tt, "wizard-"+code+"-"+theme)
			a.beginIntent(intentManageCard)
			a.showReview(&camera.Deployment{
				Target: camera.Volume{Drive: "E:"}, Version: version, Existing: true, Update: true,
				CardState: camera.CardState{Installed: "0.2.2", LastBoot: "ok", BootVersion: "0.2.2", CanPause: true},
			}, false)
			saveView(t, tt, "card-"+code+"-"+theme)
			tt.Close()
			a.setup = nil
			a.flow.Set(desktop)
		}

		a.page.Set(1)
		captureReadmeCamera(t, a, dir, code)
	}
}

// The DLL holds camera state, including pending style notices, across card
// mounts. Start each language with a fresh camera for identical frames.
func captureReadmeCamera(t *testing.T, a *studio, dir, code string) {
	t.Helper()
	engine, err := simulator.LoadDLL(os.Getenv("PRISMANTA_TEST_DLL"))
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	v := newSimWindow(engine, false)
	if err := a.mountPreview(v, true); err != nil {
		t.Fatal(err)
	}
	// Follow the camera's own picker and return to Films for the loop.
	const set, back, frontPrev, frontNext, rearNext = 5, 7, 11, 12, 14
	// Show the first eight films through Velvia and Fortia, then switch
	// between V-Log L and Standard using the first two Quick LUTs.
	keys := []int{rearNext, rearNext, rearNext, rearNext, rearNext, rearNext, rearNext,
		back, frontNext, set, rearNext, rearNext, back, frontPrev}
	for i := 0; i <= len(keys); i++ {
		if i > 0 {
			engine.Key(keys[i-1])
			v.paint(false, false)
		}
		if err := simulator.SavePNG(filepath.Join(dir, fmt.Sprintf("g100d-%s-%02d.png", code, i)), v.image); err != nil {
			t.Fatal(err)
		}
	}
}

func captureWizard(t *testing.T) {
	options, _, err := parseLaunch([]string{"--dry-run"})
	if err != nil || !options.dryRun || !options.fresh || options.start != chooseAction {
		t.Fatal(options, err)
	}
	a, err := newStudio("")
	if err != nil {
		t.Fatal(err)
	}
	a.start(options)
	tt := ui.NewTester(a.view, 1220, 760)
	defer tt.Close()
	tt.Frame()
	tt.Advance(time.Second)
	click := testClick(t, tt, 250*time.Millisecond)
	wait := func(want step) {
		t.Helper()
		for range 40 {
			tt.Advance(250 * time.Millisecond)
			if a.flow.Peek() == want && a.setup.task.Peek() == idle {
				return
			}
		}
		t.Fatal(want, tt.Texts())
	}
	saveView(t, tt, "dry-run")
	click("安装（持久化）")
	wait(connect)
	saveView(t, tt, "install")
	click("下一步")
	wait(review)
	saveView(t, tt, "dry-run-persistent")
	click("下一步，准备固件")
	wait(shortcut)
	click("已确认，进入工程模式")
	wait(service)
	click("已进入工程模式")
	wait(cameraUpdate)
	tt.Advance(5700 * time.Millisecond)
	saveFrame(t, tt, "body-confirm")
	tt.Advance(8000 * time.Millisecond)
	saveFrame(t, tt, "body-updating")
	click("相机已重启，完成")
	wait(complete)
	tt.Advance(4800 * time.Millisecond)
	saveFrame(t, tt, "dry-run-complete")
	click("完成")
	wait(chooseAction)

	click("安装（RAM）")
	wait(connect)
	click("下一步")
	wait(review)
	click("写入固件和资源")
	wait(shortcut)
	a.flow.Set(eject)
	wait(eject)
	saveView(t, tt, "eject")
	click("已手动弹出")
	wait(shortcut)
	click("已确认，开始激活")
	wait(service)
	click("已进入工程模式")
	wait(complete)
	click("完成")
	wait(chooseAction)

	click("重新激活（RAM）")
	wait(service)
	click("已进入工程模式")
	wait(complete)
	saveView(t, tt, "reactivated")
	click("完成")
	wait(chooseAction)

	click("更新与管理存储卡")
	wait(connect)
	click("使用读卡器")
	wait(manageCard)
	saveView(t, tt, "manage-card")
	click("保留配置并更新")
	wait(complete)
	click("完成")
	wait(chooseAction)
	click("恢复原厂系统（卸载）")
	wait(restoreReview)
	saveView(t, tt, "dry-run-restore")
	click("下一步，连接相机")
	wait(connect)
	click("下一步")
	wait(cameraUpdate)
	click("相机已重启，下一步")
	wait(cleanupCard)
	saveView(t, tt, "dry-run-cleanup")
	click("清理恢复文件")
	wait(complete)
	click("完成")
	wait(chooseAction)

	tt.Resize(940, 640)
	click("切换主题")
	click("EN")
	click("Install (Persistent)")
	wait(connect)
	click("Next")
	wait(review)
	saveView(t, tt, "dry-run-persistent-en")
	click("Next: Prepare firmware")
	wait(shortcut)
	click("Confirm and continue")
	wait(service)
	click("Service mode ready")
	wait(cameraUpdate)
	tt.Advance(5700 * time.Millisecond)
	saveFrame(t, tt, "body-confirm-en")
	tt.Advance(8000 * time.Millisecond)
	saveFrame(t, tt, "body-updating-en")
}

func captureStudio(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Prismanta", "shelf.json")
	a, err := newStudio(path)
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1220, 760)
	defer tt.Close()
	snap := func(file string) { saveView(t, tt, file) }
	click := testClick(t, tt, time.Second)
	snap("home")
	click("安装向导")
	snap("wizard-hub")
	click("重新激活（RAM）")
	snap("reactivate")
	click("返回")
	click("安装（RAM）")
	version := firmwareVersion(t)
	a.showReview(&camera.Deployment{Target: camera.Volume{Drive: "SD"}, Version: version}, false)
	tt.Frame()
	tt.Advance(time.Second)
	snap("review")
	a.beginIntent(intentManageCard)
	a.showReview(&camera.Deployment{Target: camera.Volume{Drive: "SD"}, Version: version, Existing: true, Update: true,
		CardState: camera.CardState{Installed: "0.1.9", Backup: "0.1.8", LastBoot: "ok_bak", BootVersion: "0.1.8", CanPause: true, CanRollback: true}}, false)
	tt.Frame()
	tt.Advance(time.Second)
	snap("update")
	click("清除配置并更新…")
	snap("card-reset")
	click("取消")
	click("更多操作")
	snap("card-actions")
	click("移除固件…")
	snap("remove-firmware")
	click("取消")
	a.setup.archive = "PRISM-backup-20261227-120000"
	a.flow.Set(complete)
	tt.Frame()
	tt.Advance(time.Second)
	snap("removed")
	a.setup.archive = ""
	a.setup.intent = intentInstallPersistent
	a.setup.persistent = true
	a.setup.resourcePhase.Set("downloading")
	a.setup.transferred.Set(camera.Progress{Done: 43520, Total: 100655})
	a.flow.Set(prepareResources)
	tt.Frame()
	snap("prepare-resources")
	a.setup.intent = intentInstallRAM
	a.setup.persistent = false
	a.setup.resourcePhase.Set("")
	a.flow.Set(shortcut)
	tt.Frame()
	tt.Advance(3200 * time.Millisecond)
	saveFrame(t, tt, "fn4")
	a.flow.Set(service)
	tt.Frame()
	for _, name := range []string{"service", "service-on", "service-release"} {
		tt.Advance(840 * time.Millisecond)
		saveFrame(t, tt, name)
	}
	p := a.setup.transferred
	p.Set(camera.Progress{Done: 22, Total: 44})
	a.setup.task.Set(activating)
	tt.Frame()
	tt.Advance(time.Second)
	snap("activation-progress")
	a.setup.task.Set(idle)
	tt.Frame()
	a.flow.Set(welcome)
	tt.Frame()
	snap("welcome")
	if err := tt.Hover("安装与管理"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	snap("welcome-hover")
	click("安装与管理")
	click("返回 Studio")
	click("Everything Golden")
	snap("luts")
	click("发现")
	snap("discover")
	a.gallery.overview.ScrollTo(0, 172)
	tt.Advance(time.Second)
	snap("discover-scroll")
	a.gallery.overview.ScrollTo(0, 0)
	tt.Advance(time.Second)
	click("综合周榜")
	snap("discover-ranked")
	a.gallery.listing.ScrollTo(0, 64)
	tt.Advance(time.Second)
	snap("discover-ranked-scroll")
	click("预览 · Daydream")
	snap("creator-vlog")
	click("返回列表")
	click("返回发现")
	click("全部 LUT")
	snap("all-luts")
	a.gallery.scroll.ScrollTo(0, 78)
	tt.Advance(time.Second)
	snap("all-luts-scroll")
	a.gallery.scroll.ScrollTo(0, 0)
	tt.Advance(time.Second)
	click("预览 · Ontario")
	snap("creator")
	click("返回列表")
	click("我的 LUT")
	click("偏好")
	snap("preferences")
	click("下载线路")
	click("自定义")
	snap("download-custom")
	click("镜像优先")
	click("保存线路")
	click("下载线路")
	click("自动")
	snap("download-auto")
	click("保存线路")
	click("Fn2")
	click("长按")
	click("显示")
	snap("preferences-display")
	click("视频")
	click("同步扫描（视频 M / S 模式）")
	snap("preferences-video")
	click("同步扫描（视频 M / S 模式）")
	click("固件")
	click("自动")
	click("设备主页")
	click("Portra 400")
	snap("films")
	a.filmFilter.query.Set("NC")
	tt.Advance(time.Second)
	snap("film-search-nc")
	a.filmFilter.query.Set("")
	tt.Advance(time.Second)
	a.askToClose()
	tt.Advance(time.Second)
	snap("close-sync")
	click("取消")
	click("同步到相机")
	snap("sync")
	click("取消")
	a.local.Set(a.samplePhoto(film.SceneLandscape))
	a.sample.Set(localSample)
	tt.Frame()
	click("选择照片")
	snap("photo-picker")
	click("建筑")
	click("左右对比")
	click("Acros 100")
	tt.Resize(960, 640)
	click("切换主题")
	snap("compare")
	click("EN")
	snap("english")
	a.openInstaller()
	tt.Resize(940, 640)
	tt.Frame()
	snap("install-en")
	click("中文")
	snap("install-dark")
	click("EN")
	a.flow.Set(shortcut)
	tt.Frame()
	snap("fn4-en")
	a.flow.Set(welcome)
	tt.Frame()
	snap("welcome-en")
}
