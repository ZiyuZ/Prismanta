package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/release"
	"github.com/ZiyuZ/Prismanta/studio/simulator"
	"github.com/egoist/mygo/ui"
)

func TestTemporaryTitleBar(t *testing.T) {
	a, err := newStudio("")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []lang{false, true} {
		tt := ui.NewTester(func() { a.titleBar(l) }, 940, 44)
		tt.Frame()
		defer tt.Close()
		badge, found := tt.Find(l.t("临时模式", "Temporary"))
		install, ok := tt.Find(l.t("安装向导", "Install"))
		closeButton, visible := tt.Find(l.t("关闭", "Close"))
		if !found || !ok || !visible || install.X-badge.X-badge.W < 12 || closeButton.X+closeButton.W > 940 {
			t.Fatalf("temporary title bar: badge %v, installer %v, close %v", badge, install, closeButton)
		}
		if dir := os.Getenv("PRISMANTA_SNAP_DIR"); dir != "" {
			if err := simulator.SavePNG(filepath.Join(dir, l.t("temporary-zh.png", "temporary-en.png")), tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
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
	dir := os.Getenv("PRISMANTA_SNAP_DIR")
	if dir == "" {
		return
	}
	// Drain background preview completions on the tester's UI thread.
	for range 25 {
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	tt.Advance(time.Second)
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
func TestReadmeScreenshots(t *testing.T) {
	dir := os.Getenv("PRISMANTA_SNAP_DIR")
	if dir == "" {
		t.Skip("run just snap to capture documentation")
	}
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
			if !tt.HasText(chartTitle(l, 5)) {
				t.Fatal("missing monthly video chart")
			}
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

func TestOfflineWizard(t *testing.T) {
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
	// 1. Persistent install flow (including independent prepareResources step)
	click("安装（持久化）")
	wait(connect)
	if tt.HasText("使用读卡器") {
		t.Fatal("reader offered on first installation")
	}
	saveView(t, tt, "install")
	click("下一步")
	wait(review)
	saveView(t, tt, "dry-run-persistent")
	click("下一步，准备固件")
	click("模拟下载中断")
	if tt.HasText("选择本地文件") || tt.HasText("打开官方下载页") {
		t.Fatal("live actions in dry run")
	}
	click("重试下载")
	wait(shortcut)
	click("已确认，进入工程模式")
	wait(service)
	click("已进入工程模式")
	wait(cameraUpdate)
	if dir := os.Getenv("PRISMANTA_SNAP_DIR"); dir != "" {
		tt.Advance(5700 * time.Millisecond)
		if !tt.HasText("1.5") || !tt.HasText("否") {
			t.Fatal(tt.Texts())
		}
		if err := simulator.SavePNG(filepath.Join(dir, "body-confirm.png"), tt.Image()); err != nil {
			t.Fatal(err)
		}
		tt.Advance(8000 * time.Millisecond)
		if err := simulator.SavePNG(filepath.Join(dir, "body-updating.png"), tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	click("返回")
	wait(service)
	click("已进入工程模式")
	wait(cameraUpdate)
	click("相机已重启，完成")
	wait(complete)
	if tt.HasText("重新激活") {
		t.Fatal("persistent completion must not offer reactivation", tt.Texts())
	}
	if dir := os.Getenv("PRISMANTA_SNAP_DIR"); dir != "" {
		tt.Advance(4800 * time.Millisecond)
		if err := simulator.SavePNG(filepath.Join(dir, "dry-run-complete.png"), tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	click("完成")
	wait(chooseAction)

	// 2. RAM install flow
	click("安装（RAM）")
	wait(connect)
	click("下一步")
	wait(review)
	click("写入固件和资源")
	wait(shortcut)
	a.flow.Set(eject)
	wait(eject)
	if !tt.HasText("请安全弹出相机") || tt.HasText("等待安全弹出") || tt.HasText("PC (Storage)") {
		t.Fatal("expected text-only eject instructions", tt.Texts())
	}
	saveView(t, tt, "eject")
	click("已手动弹出")
	wait(shortcut)
	click("已确认，开始激活")
	wait(service)
	click("已进入工程模式")
	wait(complete)
	click("完成")
	wait(chooseAction)

	// 3. Reactivate (RAM) flow
	click("重新激活（RAM）")
	wait(service)
	click("已进入工程模式")
	wait(complete)
	click("完成")
	wait(chooseAction)

	// 4. Update & manage SD card flow
	click("更新与管理存储卡")
	wait(connect)
	click("使用读卡器")
	wait(manageCard)
	if !a.setup.reader {
		t.Fatal("reader intent lost")
	}
	saveView(t, tt, "manage-card")
	click("保留配置并更新")
	wait(complete)
	if !tt.HasText("安全弹出存储卡") {
		t.Fatal("missing reader instructions", tt.Texts())
	}
	click("完成")
	wait(chooseAction)
	click("更新与管理存储卡")
	wait(connect)
	click("下一步")
	wait(manageCard)
	click("更多操作")
	click("移除固件…")
	click("确认移除")
	wait(complete)
	click("完成")
	wait(chooseAction)

	// 5. Restore stock firmware (Uninstall) flow — accessible right from the hub!
	click("恢复原厂系统（卸载）")
	wait(restoreReview)
	saveView(t, tt, "dry-run-restore")
	click("下一步，连接相机")
	wait(connect)
	if tt.HasText("使用读卡器") {
		t.Fatal("reader offered for restore")
	}
	click("下一步")
	wait(cameraUpdate)
	click("相机已重启，下一步")
	wait(cleanupCard)
	saveView(t, tt, "dry-run-cleanup")
	click("清理恢复文件")
	wait(complete)
	click("完成")
	wait(chooseAction)

	// 6. English dark-mode walkthrough at minimum window size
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
	if dir := os.Getenv("PRISMANTA_SNAP_DIR"); dir != "" {
		tt.Advance(5700 * time.Millisecond)
		if err := simulator.SavePNG(filepath.Join(dir, "body-confirm-en.png"), tt.Image()); err != nil {
			t.Fatal(err)
		}
		tt.Advance(8000 * time.Millisecond)
		if err := simulator.SavePNG(filepath.Join(dir, "body-updating-en.png"), tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	click("Camera restarted, finish")
	wait(complete)
	click("Done")
	wait(chooseAction)
}

func TestStudio(t *testing.T) {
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
	if a.pending() {
		t.Fatal("unexpected changes at startup")
	}
	if !tt.DragRegionAt(ui.Point{X: 600, Y: 20}) {
		t.Fatal("no title bar drag region")
	}
	tt.ClickCount(ui.Point{X: 600, Y: 20}, 2)
	if tt.TitleBarDoubleClicks() != 1 {
		t.Fatal("title bar double click was not forwarded")
	}
	for _, button := range []string{"最小化", "最大化", "关闭", "切换主题", "设备主页", "胶片模拟", "LUT 库", "安装向导", "同步到相机"} {
		rect, ok := tt.Find(button)
		if !ok || tt.DragRegionAt(rect.Center()) {
			t.Fatalf("missing or draggable title button: %s", button)
		}
		if button == "最大化" && !tt.MaximizeButton().Contains(rect.Center()) {
			t.Fatal("snap region missing")
		}
	}
	click("安装向导")
	if a.flow.Peek() != chooseAction {
		t.Fatal("installer button")
	}
	snap("wizard-hub")
	click("重新激活（RAM）")
	if a.flow.Peek() != service || !tt.HasText("进入工程模式") || tt.HasText("写入固件") {
		t.Fatal("reactivation should go straight to service mode", tt.Texts())
	}
	snap("reactivate")
	click("返回")
	click("安装（RAM）")
	if tt.HasText("使用读卡器") {
		t.Fatal("reader offered for RAM install")
	}
	version := firmwareVersion(t)
	a.showReview(&camera.Deployment{Target: camera.Volume{Drive: "SD"}, Version: version}, false)
	tt.Frame()
	tt.Advance(time.Second)
	snap("review")
	firstChoice, ok := tt.Find("精选")
	secondChoice, secondOK := tt.Find("全部")
	if !ok || !secondOK || firstChoice.W != secondChoice.W {
		t.Fatal("preset widths", firstChoice, secondChoice)
	}
	a.beginIntent(intentManageCard)
	a.showReview(&camera.Deployment{Target: camera.Volume{Drive: "SD"}, Version: version,
		CardState: camera.CardState{Installed: version, StagedPackage: true}}, true)
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("存储卡尚未安装") || tt.HasText("清理更新包") || tt.HasText("移除固件") || tt.HasText("写入固件") {
		t.Fatal("unconfigured reader card exposed management actions", tt.Texts())
	}
	click("返回选择安装")
	click("更新与管理存储卡")
	a.showReview(&camera.Deployment{Target: camera.Volume{Drive: "SD"}, Version: version, Existing: true, Update: true,
		CardState: camera.CardState{Installed: "0.1.9", Backup: "0.1.8", LastBoot: "ok_bak", BootVersion: "0.1.8", CanPause: true, CanRollback: true}}, false)
	tt.Frame()
	tt.Advance(time.Second)
	snap("update")
	if !tt.HasText("可更新至") || tt.HasText("请勿断电") {
		t.Fatal("SD update must not imply a camera firmware update", tt.Texts())
	}
	if tt.HasText("暂时停用…") || !tt.HasText("保留配置并更新") {
		t.Fatal("card actions misplaced", tt.Texts())
	}
	click("清除配置并更新…")
	snap("card-reset")
	click("取消")
	if a.setup.configuration.Peek() != 0 {
		t.Fatal("cancelled reset remained selected")
	}
	click("更多操作")
	snap("card-actions")
	click("暂时停用…")
	click("取消")
	click("更多操作")
	click("回退至备份…")
	click("取消")
	click("更多操作")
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
	if dir := os.Getenv("PRISMANTA_SNAP_DIR"); dir != "" {
		tt.Advance(3200 * time.Millisecond)
		if err := simulator.SavePNG(filepath.Join(dir, "fn4.png"), tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	a.flow.Set(service)
	tt.Frame()
	if dir := os.Getenv("PRISMANTA_SNAP_DIR"); dir != "" {
		// Capture exact points on the animation without saveView's settling delay.
		for _, name := range []string{"service", "service-on", "service-release"} {
			tt.Advance(840 * time.Millisecond)
			if err := simulator.SavePNG(filepath.Join(dir, name+".png"), tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	p := a.setup.transferred
	p.Set(camera.Progress{Done: 22, Total: 44})
	a.setup.task.Set(activating)
	tt.Frame()
	tt.Advance(time.Second)
	if !tt.HasText("正在写入  50%") {
		t.Fatal("missing activation progress", tt.Texts())
	}
	snap("activation-progress")
	p.Set(camera.Progress{Done: 44, Total: 44})
	tt.Frame()
	if !tt.HasText("正在校验…") {
		t.Fatal("missing verification phase", tt.Texts())
	}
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
	if a.page.Peek() != 2 || a.lutIndex.Peek() != 1 {
		t.Fatal("LUT shortcut")
	}
	snap("luts")
	click("发现")
	snap("discover")
	a.gallery.overview.ScrollTo(0, 172)
	tt.Advance(time.Second)
	snap("discover-scroll")
	a.gallery.overview.ScrollTo(0, 0)
	tt.Advance(time.Second)
	for group := range 6 {
		if !tt.HasText(chartTitle(false, group)) {
			t.Fatal("missing chart", group, tt.Texts())
		}
	}
	click("综合周榜")
	if !tt.HasText("50 项") {
		t.Fatal("incomplete chart", tt.Texts())
	}
	snap("discover-ranked")
	a.gallery.listing.ScrollTo(0, 64)
	tt.Advance(time.Second)
	snap("discover-ranked-scroll")
	click("预览 · Daydream")
	if !tt.HasText("V-Log L 自动切换") {
		t.Fatal("missing V-Log L guidance", tt.Texts())
	}
	snap("creator-vlog")
	click("返回列表")
	if !tt.HasText("50 项") || a.gallery.listing.Y() != 64 {
		t.Fatal("chart lost after preview")
	}
	click("返回发现")
	a.gallery.region.Set(1)
	tt.Advance(time.Second)
	click("照片周榜")
	if !tt.HasText("照片周榜 · 亚洲") || !tt.HasText("50 项") {
		t.Fatal("missing regional chart", tt.Texts())
	}
	click("返回发现")
	a.gallery.region.Set(0)
	tt.Advance(time.Second)
	a.gallery.search.Set("Ontario")
	tt.Advance(time.Second)
	if !tt.HasText("1 项") || !tt.HasText("搜索结果") {
		t.Fatal("search did not return unique results", tt.Texts())
	}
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
	if a.currentLUT().Name != "Ontario" {
		t.Fatal("gallery preview did not reach the photo picker")
	}
	click("返回列表")
	click("我的 LUT")
	click("SnowGlow")
	if a.lutIndex.Peek() != 2 {
		t.Fatal("LUT selection")
	}
	click("偏好")
	snap("preferences")
	click("下载线路")
	click("自定义")
	snap("download-custom")
	click("镜像优先")
	click("保存线路")
	if a.settings.UpdateSource.Route != release.Mirror {
		t.Fatal("mirror selection lost")
	}
	click("下载线路")
	click("自动")
	snap("download-auto")
	click("保存线路")
	if a.settings.UpdateSource.Route != release.Auto {
		t.Fatal("auto selection lost")
	}
	films, quick := a.selectedFilms(), a.quickIDs()
	click("胶片模拟 · 全部")
	click("快捷 LUT · 全部")
	if len(a.selectedFilms()) != len(a.slots) || len(a.quickIDs()) != len(a.luts) {
		t.Fatal("bulk selection")
	}
	click("胶片模拟 · 精选")
	click("快捷 LUT · 精选")
	if !slices.Equal(a.selectedFilms(), films) || !slices.Equal(a.quickIDs(), quick) {
		t.Fatal("restore featured sets")
	}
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
	if p := a.prefs.value(); p.Key != "Fn2" || !p.Hold || p.UpdateMode != 2 {
		t.Fatal(p)
	}
	click("设备主页")
	click("Portra 400")
	if !tt.HasText("强度") || a.selected.Peek() != "Portra 400" {
		t.Fatal(tt.Texts())
	}
	snap("films")
	a.filmFilter.query.Set("NC")
	tt.Advance(time.Second)
	if _, ok := tt.Find("切换胶片选择 · Classic Neg"); !ok {
		t.Fatal("Classic Neg missing from search", tt.Texts())
	}
	snap("film-search-nc")
	a.filmFilter.query.Set("")
	tt.Advance(time.Second)
	a.askToClose()
	tt.Advance(time.Second)
	snap("close-sync")
	click("取消")
	if !a.pending() || a.closing {
		t.Fatal("cancelled close")
	}
	click("同步到相机")
	snap("sync")
	click("取消")
	click("切换胶片选择 · Classic Neg")
	if len(a.selectedFilms()) != len(films)-1 {
		t.Fatal("remove film")
	}
	click("已选")
	if _, ok := tt.Find("Classic Neg"); ok {
		t.Fatal("excluded film in selection")
	}
	click("全部")
	a.local.Set(a.samplePhoto(film.SceneLandscape))
	a.sample.Set(localSample)
	tt.Frame()
	if a.sample.Peek() != localSample {
		t.Fatal("local photo selection lost")
	}
	click("选择照片")
	snap("photo-picker")
	click("建筑")
	if a.sample.Peek() != film.SceneCity {
		t.Fatal("cannot return from local photo to sample")
	}
	click("左右对比")
	if !a.compare.Peek() {
		t.Fatal("comparison did not open")
	}
	click("Acros 100")
	if a.selected.Peek() != "Acros 100" {
		t.Fatal(a.selected.Peek())
	}
	tt.Resize(960, 640)
	click("切换主题")
	snap("compare")
	click("EN")
	if !tt.HasText("Shadows") {
		t.Fatal(tt.Texts())
	}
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
	click("Film simulations")
	if a.page.Peek() != 1 || a.flow.Peek() != desktop {
		t.Fatal("welcome navigation")
	}
	tt.Resize(960, 640)
	tt.Frame()
	first, ok := tt.Find("Classic Neg")
	if !ok {
		t.Fatal("missing first film")
	}
	third, ok := tt.Find("Vision 2383")
	if !ok {
		t.Fatal("missing third film")
	}
	tt.Drag(first.Center(), ui.Point{X: third.Center().X, Y: third.Center().Y + 8})
	tt.Advance(time.Second)
	if a.order.Peek()[0] != "Portra 400" {
		t.Fatal(a.order.Peek()[:4])
	}
	click("Acros 100")
	a.slots["Acros 100"].strength.Set(40)
	tt.Frame()
	click("Reset")
	if a.slots["Acros 100"].strength.Peek() != 100 {
		t.Fatal("reset failed")
	}
	a.slots["Acros 100"].contrast.Set(6)
	tt.Frame()
	click("Sync with camera")
	click("Keep locally")
	restored, err := newStudio(path)
	if err != nil {
		t.Fatal(err)
	}
	if restored.prefs.value() != a.prefs.value() {
		t.Fatal("lost preferences")
	}
	if !restored.pending() {
		t.Fatal("saving a draft cleared the sync reminder")
	}
	if restored.slots["Classic Neg"].included.Peek() {
		t.Fatal("lost film selection")
	}
	if restored.order.Peek()[0] != "Portra 400" || restored.slots["Acros 100"].contrast.Peek() != 6 {
		t.Fatal("local changes lost")
	}
	click("Search")
	tt.Type("Ilford")
	tt.Advance(time.Second)
	if a.slots[a.selected.Peek()].Brand != "ILFORD" {
		t.Fatal(a.selected.Peek())
	}
}

func TestFilteredMove(t *testing.T) {
	order := []string{"a", "b", "c", "d"}
	visible := []string{"a", "c", "d"}
	got := replaceVisible(order, visible, ui.MoveItems(visible, []int{0}, 3))
	if !slices.Equal(got, []string{"c", "b", "d", "a"}) {
		t.Fatal(got)
	}
}
