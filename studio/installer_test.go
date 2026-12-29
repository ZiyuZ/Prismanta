package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/release"
	"github.com/egoist/mygo/ui"
)

type installFixture struct {
	root      string
	phase     atomic.Int32
	ejections int
	ejectErr  error
	interrupt bool
}

func (f *installFixture) Eject(root string, report func(camera.Progress)) error {
	if root != f.root {
		return camera.ErrTarget
	}
	f.ejections++
	if f.ejectErr != nil {
		report(camera.Progress{Done: 4, Total: 5})
	}
	return f.ejectErr
}
func (f *installFixture) DetectService() (camera.ServiceState, error) {
	switch f.phase.Load() {
	case 0:
		return camera.NeedsDriver, nil
	case 2:
		f.phase.Store(3) // first connection still present
	case 3:
		f.phase.Add(1)
		return camera.Absent, nil
	}
	return camera.WinUSB, nil
}
func (f *installFixture) InstallDriver() (camera.DriverResult, error) {
	f.phase.Store(1)
	return camera.DriverReady, nil
}
func (f *installFixture) Activate(expected camera.Progress, report func(camera.Progress)) (camera.Activation, error) {
	if expected != (camera.Progress{}) {
		return camera.Activation{}, camera.ErrTarget
	}
	if f.interrupt && f.phase.CompareAndSwap(1, 2) {
		return camera.Activation{State: camera.Interrupted}, io.ErrUnexpectedEOF
	}
	start := int32(1)
	if f.interrupt {
		start = 4
	}
	if !f.phase.CompareAndSwap(start, 7) {
		return camera.Activation{}, camera.ErrTarget
	}
	report(camera.Progress{Done: 44, Total: 44})
	return camera.Activation{State: camera.Installed}, nil
}
func (f *installFixture) InspectBody([]byte) (camera.BodyState, error) {
	return camera.BodyState{Kind: camera.BodyStock, StockVersion: 0x0150, KeyState: "stock", HookState: "stock"}, nil
}
func (f *installFixture) StagePublicKey(_ []byte, report func(camera.Progress)) (camera.Activation, error) {
	if report != nil {
		report(camera.Progress{Done: 32, Total: 32})
	}
	return camera.Activation{State: camera.Installed, Progress: camera.Progress{Done: 32, Total: 32}}, nil
}

// Exercise the whole wizard with a temporary directory and a scripted
// service boundary. No system device enumeration, driver or network calls.
func TestInstall(t *testing.T) {
	t.Run("single session", func(t *testing.T) { testInstall(t, false) })
	t.Run("reconnect after interruption", func(t *testing.T) { testInstall(t, true) })
}

func waitForWizard(t *testing.T, tt *ui.Tester, ready func() bool) {
	t.Helper()
	for limit := time.Now().Add(7 * time.Second); time.Now().Before(limit); {
		tt.Frame()
		if ready() {
			tt.Advance(time.Second)
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("wizard timed out", tt.Texts())
}

func TestReactivateWithoutStorage(t *testing.T) {
	a, err := newStudio("")
	if err != nil {
		t.Fatal(err)
	}
	a.folder = t.TempDir()
	a.detect = func() (camera.Volume, error) { return camera.Volume{}, camera.ErrMissing }
	device := &installFixture{}
	device.phase.Store(1)
	a.device = device
	a.start(launch{start: chooseAction})
	tt := ui.NewTester(a.view, 940, 640)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("重新激活（RAM）"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	waitForWizard(t, tt, func() bool { return a.flow.Peek() == complete })
	if !a.setup.activated || a.setup.plan != nil || device.phase.Load() != 7 || device.ejections != 0 || tt.HasText("写入固件") {
		t.Fatal("reactivation must skip storage", tt.Texts())
	}
	saveView(t, tt, "reactivated")
}

func testInstall(t *testing.T, interrupt bool) {
	a, err := newStudio("")
	if err != nil {
		t.Fatal(err)
	}
	a.folder = t.TempDir()
	if err = os.WriteFile(filepath.Join(a.folder, release.File), []byte("G100testPrismanta v0.1.9\x00PRISM:LIB3\x00"), 0600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	a.detect = func() (camera.Volume, error) { return camera.Volume{Root: root, Serial: 1, Drive: "TEST"}, nil }
	device := &installFixture{root: root, interrupt: interrupt}
	a.device = device
	a.start(launch{fresh: true})
	tt := ui.NewTester(a.view, 940, 640)
	defer tt.Close()
	wait := func(st step) {
		t.Helper()
		waitForWizard(t, tt, func() bool { return a.flow.Peek() == st && !a.writing })
	}
	click := testClick(t, tt, time.Second)
	reopen := func() {
		t.Helper()
		click("完成")
		wait(desktop)
		click("安装向导")
		wait(chooseAction)
	}
	wait(welcome)
	click("安装与管理")
	wait(chooseAction)
	click("安装（RAM）")
	wait(review)
	if tt.HasText("我的配置") || a.setup.selection.Peek() != featuredPreset {
		t.Fatal("fresh presets", tt.Texts())
	}
	click("全部")
	if a.setup.selection.Peek() != allPreset {
		t.Fatal("selection did not change")
	}
	click("精选")
	if _, err = os.Stat(filepath.Join(root, "PRISM")); !os.IsNotExist(err) {
		t.Fatal("automatic write")
	}
	defaults := a.entries()
	click("写入固件和资源")
	wait(shortcut)
	click("已确认，开始激活")
	wait(driver)
	click("安装驱动")
	if interrupt {
		waitForWizard(t, tt, func() bool { return a.dialog.Peek() != nil })
		d := a.dialog.Peek()
		if d == nil || !strings.Contains(d.detail, "相机响应不完整") || strings.Contains(d.detail, "EOF") {
			t.Fatal("lost interruption recovery", tt.Texts())
		}
		click("知道了")
	}
	wait(complete)
	if device.phase.Load() != 7 || !a.setup.activated {
		t.Fatal("unexpected session sequence")
	}
	click("完成")
	wait(desktop)
	if interrupt {
		return
	}
	if err = os.WriteFile(filepath.Join(root, "PRISM", "BOOT.RUN"), []byte("ok 0.1.9"), 0600); err != nil {
		t.Fatal(err)
	}
	click("安装向导")
	wait(chooseAction)
	click("更新与管理存储卡")
	wait(manageCard)
	device.ejectErr = camera.ErrEjectBusy
	click("保留配置并重写")
	wait(eject)
	if !tt.HasText("尝试 5 次后") {
		t.Fatal("missing exhausted retries", tt.Texts())
	}
	device.ejectErr = nil
	click("重试弹出")
	wait(complete)
	if a.setup.activated || device.phase.Load() != 7 {
		t.Fatal("file update should skip activation")
	}
	reopen()
	device.phase.Store(1)
	ejections := device.ejections
	click("重新激活（RAM）")
	wait(complete)
	if !a.setup.activated || device.phase.Load() != 7 || device.ejections != ejections {
		t.Fatal("expected direct reactivation without storage", tt.Texts())
	}
	reopen()
	click("更新与管理存储卡")
	wait(manageCard)
	click("清除配置并重写…")
	click("清除配置并写入")
	wait(complete)
	if !tt.HasText("关机后再开机") || !tt.HasText("恢复默认配置") || !a.entries().Equal(defaults) {
		t.Fatal("reset should restart with the featured shelf", tt.Texts())
	}
	reopen()
	click("更新与管理存储卡")
	wait(manageCard)
	click("更多操作")
	click("移除固件…")
	click("取消")
	if _, err = os.Stat(filepath.Join(root, "PRISM", "FW.BIN")); err != nil {
		t.Fatal(err)
	}
	click("更多操作")
	click("移除固件…")
	click("确认移除")
	wait(complete)
	if a.setup.archive == "" || tt.HasText("重启后未加载？重新激活") || a.setup.activated {
		t.Fatal("wrong removal result", tt.Texts())
	}
	reopen()
	click("安装（RAM）")
	wait(review)
	if !tt.HasText("精选") || a.setup.plan.Update {
		t.Fatal("not a fresh installation", tt.Texts())
	}
}
func TestSettingsAndEntryPoints(t *testing.T) {
	for _, arg := range []string{"--install", "--welcome", "--preferences", "--sim", "--version", "--updated"} {
		if _, _, err := parseLaunch([]string{arg}); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "studio.json")
	a, err := newStudio(path)
	if err != nil {
		t.Fatal(err)
	}
	a.start(launch{})
	if a.flow.Peek() != welcome {
		t.Fatal("first run")
	}
	a.toggleLanguage()
	a.enterStudio()
	cfg := loadSettings(path, false)
	if !cfg.English || !cfg.Started {
		t.Fatal(cfg)
	}
	a.start(launch{})
	if a.flow.Peek() != desktop {
		t.Fatal("unexpected welcome")
	}
	a.settings.ShowWelcome = true
	a.storeSettings()
	a.settings = loadSettings(path, false)
	a.start(launch{})
	if a.flow.Peek() != welcome {
		t.Fatal("welcome setting lost")
	}
	a.start(launch{start: connect})
	if a.flow.Peek() != connect {
		t.Fatal("explicit installer must win")
	}
}
