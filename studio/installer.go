package main

import (
	"errors"
	"io"
	"time"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/release"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type step int

const (
	desktop step = iota
	welcome
	connect
	review
	manageCard
	eject
	shortcut
	service
	driver
	complete
)

type installOperation int

const (
	idle installOperation = iota
	deploying
	removing
	toggling
	rollingBack
	ejecting
	binding
	activating
)

type installation struct {
	task                           *ui.Signal[installOperation]
	transferred                    *ui.Signal[camera.Progress]
	image                          *ui.Signal[[]byte]
	plan                           *camera.Deployment
	backup                         *ui.Signal[bool]
	selection, configuration       *ui.Signal[int]
	status                         *ui.Signal[string]
	reader, waitRemoval, activated bool
	reactivating                   bool
	archive                        string
	cardAction                     installOperation
	initialPreset                  int
	generation                     int
}

func newInstallation() *installation {
	return &installation{
		task: ui.NewSignal(idle), transferred: ui.NewSignal(camera.Progress{}),
		backup: ui.NewSignal(true), selection: ui.NewSignal(featuredPreset), configuration: ui.NewSignal(0),
		status: ui.NewSignal(""), image: ui.NewSignalFunc[[]byte](nil, nil),
	}
}

func (w *installation) firstInstall() bool {
	return w.plan != nil && !w.plan.Existing && w.plan.Installed == ""
}

// A matching firmware file alone is not a complete installation.
func (w *installation) sameVersion() bool {
	d := w.plan
	return d != nil && d.Existing && d.Installed != "" && d.Installed == d.Version
}

func (w *installation) cardDisabled() bool {
	return w.plan != nil && w.plan.Disabled != (w.cardAction == toggling)
}

func (a *studio) openInstaller() {
	if a.writing || a.importing.Peek() {
		return
	}
	a.setup = newInstallation()
	a.flow.Set(connect)
}

// Each connection attempt resolves the chosen image once, even while polling.
func (a *studio) prepareInstallation() func(camera.Detector) (*camera.Deployment, error) {
	image, folder := a.setup.image.Peek(), a.folder
	return func(detect camera.Detector) (*camera.Deployment, error) {
		if image == nil {
			var err error
			image, err = release.Preferred(folder)
			if err != nil {
				return nil, err
			}
		}
		return camera.Prepare(detect, image)
	}
}

// Invalidate pending polls and file dialogs when the user changes steps.
func (a *studio) installationStep() func() bool {
	w, st := a.setup, a.flow.Peek()
	w.generation++
	token := w.generation
	return func() bool { return !a.closing && a.setup == w && w.generation == token && a.flow.Peek() == st }
}

func (a *studio) monitor(st step) {
	w := a.setup
	if w == nil || a.writing || (st == connect && a.detect == nil) || (st == service && a.device == nil) {
		return
	}
	current := a.installationStep()
	c := ui.Current()
	prepare := a.prepareInstallation()
	deadline := time.Now().Add(60 * time.Second)
	var poll func()
	poll = func() {
		if !current() {
			return
		}
		if time.Now().After(deadline) {
			w.status.Set("timeout")
			return
		}
		if a.dialog.Peek() != nil && st != service {
			time.AfterFunc(time.Second, func() { c.Post(poll) })
			return
		}
		go func() {
			var plan *camera.Deployment
			var err error
			var state camera.ServiceState
			if st == connect {
				plan, err = prepare(a.detect)
			} else {
				state, err = a.device.DetectService()
			}
			c.Post(func() {
				if !current() {
					return
				}
				if st == connect && err == nil {
					a.showReview(plan, false)
					return
				}
				if errors.Is(err, release.ErrImage) {
					w.status.Set("no-image")
					return
				}
				if err != nil && !errors.Is(err, camera.ErrMissing) {
					w.status.Set("error")
					a.installError(err)
					return
				}
				if st == service && a.handleService(state) {
					return
				}
				delay := 500 * time.Millisecond
				if w.waitRemoval {
					delay = 250 * time.Millisecond
				}
				time.AfterFunc(delay, func() { c.Post(poll) })
			})
		}()
	}
	poll()
}

// Return true when another step takes over polling.
func (a *studio) handleService(state camera.ServiceState) bool {
	w := a.setup
	// A dropped reply requires a new USB session before resuming.
	if state == camera.Absent {
		w.waitRemoval = false
	}
	if w.waitRemoval {
		w.status.Set("remove")
		return false
	}
	w.status.Set(string(state))
	if a.dialog.Peek() != nil {
		return false
	}
	switch state {
	case camera.NeedsDriver:
		a.flow.Set(driver)
	case camera.WinUSB:
		a.activate()
	default:
		return false
	}
	return true
}

func (a *studio) installError(err error) {
	t := lang(a.english.Peek()).t
	msg := err.Error()
	switch {
	case errors.Is(err, camera.ErrCleanup):
		msg = t("驱动证书清理失败，请按照 WinUSB 文档检查 Windows 证书存储。", "Driver certificate cleanup failed. Check Windows certificate stores as described in the WinUSB guide.")
	case errors.Is(err, camera.ErrActivation):
		msg = t("机身版本或激活状态不匹配。请确认原厂固件为 V1.5，断开 USB 并重新装入电池后重试。", "Unexpected firmware or activation state. Check for stock V1.5, disconnect USB, remove and reinsert the battery, then retry.")
	case a.flow.Peek() == service && (errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) || errors.Is(err, camera.ErrTimeout)):
		msg = t("相机响应不完整。请保持 USB 连接，关机后按住 Fn4 + WB + DISP 开机。Studio 将重新检查激活进度。", "The camera response was incomplete. Keep USB connected and turn off the camera. Hold Fn4 + WB + DISP while switching on. Studio will check progress again.")
	case a.flow.Peek() == service:
		msg = t("无法完成 USB 通信。请检查连接并重新进入工程模式。", "USB communication failed. Check the connection and restart in service mode.")
	case errors.Is(err, camera.ErrDowngrade):
		msg = t("卡上固件版本较新，请先检查更新。", "Newer firmware on card. Check for updates first.")
	case errors.Is(err, camera.ErrReadOnly):
		msg = t("存储卡处于只读状态。", "The SD card is read-only.")
	case errors.Is(err, camera.ErrMultiple):
		msg = t("请仅连接一台 G100D。", "Connect only one G100D.")
	case errors.Is(err, release.ErrImage):
		msg = t("未找到兼容固件。请先在 Studio 中检查更新。", "No compatible firmware. Check for updates in Studio.")
	case errors.Is(err, camera.ErrChanged), errors.Is(err, camera.ErrTarget), errors.Is(err, camera.ErrMissing):
		msg = t("设备或机身设置已变化，请重新连接。", "The camera or its settings changed. Reconnect and retry.")
	case errors.Is(err, camera.ErrInstall), errors.Is(err, camera.ErrInvalid):
		msg = t("无法识别存储卡上的固件或资源库，未覆盖现有配置。", "Unrecognized firmware or library. Existing settings were preserved.")
	}
	a.notice(t("安装暂停", "Installation paused"), msg)
}
func (a *studio) chooseReader() { a.chooseSource(mygo.OpenDialogOptions{Directory: true}) }
func (a *studio) pickFirmware() {
	a.chooseSource(mygo.OpenDialogOptions{Title: release.File, Filters: []mygo.FileFilter{{Name: "Prismanta", Extensions: []string{"bin"}}}})
}

func (a *studio) chooseSource(opts mygo.OpenDialogOptions) {
	w, c := a.setup, ui.Current()
	current, prepare := a.installationStep(), a.prepareInstallation()
	opts.Parent = a.window
	go func() {
		paths, err := mygo.Dialog.Open(opts)
		var plan *camera.Deployment
		var image []byte
		if err == nil && len(paths) > 0 {
			if opts.Directory {
				plan, err = prepare(camera.Reader(paths[0]))
				if err == nil && !plan.Update && !(plan.Existing && (plan.CanRollback || plan.Corrupted)) {
					err = camera.ErrInstall
				}
			} else {
				image, err = release.ReadFirmware(paths[0])
			}
		}
		c.Post(func() {
			if !current() {
				return
			}
			switch {
			case err != nil:
				a.installError(err)
				if opts.Directory {
					w.status.Set("error")
					return
				}
			case plan != nil:
				a.showReview(plan, true)
				return
			case image != nil:
				w.image.Set(image)
				if a.flow.Peek() == review {
					w.plan, w.reader = nil, false
					a.flow.Set(connect)
					return
				}
			}
			if a.flow.Peek() == connect {
				w.status.Set("")
				a.monitor(connect)
			}
		})
	}()
}

func (a *studio) busy(label, detail string, work func() func()) {
	if a.writing {
		return
	}
	a.writing = true
	a.dialog.Set(&dialog{title: label, detail: detail, busy: true})
	c := ui.Current()
	go func() {
		done := work()
		c.Post(func() {
			a.writing = false
			a.dialog.Set(nil)
			done()
		})
	}()
}

// Each operation owns the panel until its worker has returned. The UI thread
// publishes progress and performs the transition to the next step together.
func (a *studio) installTask(task installOperation, work func(func(camera.Progress)) func()) {
	if a.writing {
		return
	}
	c, w := ui.Current(), a.setup
	a.writing = true
	w.generation++
	token := w.generation
	w.transferred.Set(camera.Progress{})
	w.task.Set(task)
	go func() {
		done := work(func(p camera.Progress) {
			c.Post(func() {
				if a.setup == w && w.generation == token && w.task.Peek() == task {
					w.transferred.Set(p)
				}
			})
		})
		c.Post(func() {
			a.writing = false
			w.task.Set(idle)
			done()
		})
	}()
}

const (
	featuredPreset  = int(film.FeaturedLUTs)
	allPreset       = int(film.AllLUTs)
	styleTestPreset = int(film.StyleTestLUTs)
)

var customPreset = styleTestPreset + option(developmentBuild)

func (a *studio) showReview(plan *camera.Deployment, reader bool) {
	w := a.setup
	w.plan, w.reader = plan, reader
	w.configuration.Set(0)
	featured, all := true, true
	for _, v := range a.slots {
		on := v.included.Peek()
		featured = featured && on == v.Featured
		all = all && on
	}
	list := a.lutEntries()
	switch {
	case featured && film.FeaturedLUTs.Matches(list, len(a.community)):
		w.initialPreset = featuredPreset
	case all && film.AllLUTs.Matches(list, len(a.community)):
		w.initialPreset = allPreset
	case developmentBuild && featured && film.StyleTestLUTs.Matches(list, len(a.community)):
		w.initialPreset = styleTestPreset
	default:
		w.initialPreset = customPreset
	}
	w.selection.Set(w.initialPreset)
	a.flow.Set(review)
}

func (a *studio) installShelf() film.Shelf {
	s := a.entries()
	choice := a.setup.selection.Get()
	if choice != a.setup.initialPreset {
		for i, e := range s.Films {
			s.Films[i].Excluded = choice != allPreset && !a.slots[e.Name].Featured
		}
		s.LUTs = film.LUTPreset(choice).Select(s.LUTs)
	}
	return s
}

func (a *studio) deploy() {
	t := lang(a.english.Peek()).t
	w := a.setup
	reset := w.plan.Existing && w.configuration.Peek() == 1
	english, backup := a.english.Peek(), w.backup.Peek()
	var shelf film.Shelf
	if !w.plan.Existing {
		shelf = a.installShelf()
	}
	a.installTask(deploying, func(report func(camera.Progress)) func() {
		var saved film.Shelf
		var err error
		if reset {
			saved, err = w.plan.RestoreDefaults(english, backup, report)
		} else {
			saved, err = w.plan.Commit(shelf, backup, report)
		}
		if err != nil || saved.CameraStamp == "" {
			return func() { a.finishCardTask(err) }
		}
		saveErr := a.saveLocal(saved)
		return func() {
			if reset {
				a.resetPreview()
			}
			a.useCamera(saved)
			if saveErr == nil {
				a.saved.Set(saved)
			} else {
				a.notice(t("无法保存本机配置", "Could not save local settings"), saveErr.Error())
			}
			a.finishCardTask(nil)
		}
	})
}
func (a *studio) confirmRemoval() {
	w, t := a.setup, lang(a.english.Peek()).t
	d := w.plan
	target := d.Target.Drive
	if d.Installed != "" {
		target += "   Prismanta v" + d.Installed
	}
	a.confirmDestructive(t("从存储卡移除 Prismanta？", "Remove Prismanta from the card?"),
		target+"\n\n"+
			t("删除卡上的主程序，备份其余资源和设置。照片不受影响。此操作不会移除机身中的加载程序，也不会恢复原厂固件。",
				"Delete the main program on this card and archive its library and settings. Photos are unaffected. This does not remove a loader from the camera or restore stock firmware."),
		action{t("确认移除", "Remove"), func() {
			a.installTask(removing, func(_ func(camera.Progress)) func() {
				archive, err := d.RemoveFirmware()
				return func() {
					w.archive = archive
					a.finishCardTask(err)
				}
			})
		}})
}

func (a *studio) confirmCardAction(op installOperation) {
	w, t := a.setup, lang(a.english.Peek()).t
	d := w.plan
	label := t("暂时停用", "Disable")
	detail := t("下次启动时不加载这张卡上的 Prismanta。保留固件、资源和设置。", "Skip Prismanta on this card at the next startup. Keep its firmware, library and settings.")
	work := func() error { return d.SetEnabled(d.Disabled) }
	switch {
	case op == rollingBack:
		label = t("回退至备份", "Restore backup")
		transition := "v" + d.Backup
		if d.Installed != "" {
			transition = "v" + d.Installed + "  →  " + transition
		}
		detail = t("用备份替换卡上的主程序，保留当前资源和设置。", "Replace the main program on this card with its backup. Keep the current library and settings.") +
			"\n\n" + transition
		work = d.RollbackToBackup
	case d.Disabled:
		label = t("重新启用", "Enable")
		detail = t("允许相机在下次启动时加载这张卡上的 Prismanta。", "Allow Prismanta to load from this card at the next startup.")
	}
	a.ask(label+" · "+d.Target.Drive, detail, a.cancel(), action{label, func() {
		a.installTask(op, func(_ func(camera.Progress)) func() {
			err := work()
			return func() {
				w.cardAction = op
				a.finishCardTask(err)
			}
		})
	}})
}

func (a *studio) finishCardTask(err error) {
	switch {
	case err != nil:
		a.openInstaller()
		a.installError(err)
	case a.setup.reader:
		a.flow.Set(complete)
	default:
		a.ejectCamera()
	}
}

func (a *studio) ejectCamera() {
	w := a.setup
	a.installTask(ejecting, func(_ func(camera.Progress)) func() {
		err := a.device.Eject(w.plan.Target.Root)
		return func() {
			if err != nil {
				w.status.Set("eject")
				a.flow.Set(eject)
				return
			}
			a.afterEject()
		}
	})
}
func (a *studio) afterEject() {
	if a.setup.reactivating {
		a.startService()
	} else if a.setup.plan.Update || a.setup.archive != "" || a.setup.cardAction != idle || a.setup.plan.Disabled {
		a.flow.Set(complete)
	} else {
		a.flow.Set(shortcut)
	}
}
func (a *studio) reactivate() {
	w := a.setup
	w.reactivating, w.activated = true, false
	if a.flow.Peek() == review {
		a.ejectCamera()
		return
	}
	a.startService()
}
func (a *studio) startService() {
	w := a.setup
	w.status.Set("")
	a.flow.Set(service)
}
func (a *studio) bindDriver() {
	t := lang(a.english.Peek()).t
	a.installTask(binding, func(_ func(camera.Progress)) func() {
		state, err := a.device.InstallDriver()
		return func() {
			if err != nil {
				a.installError(err)
				return
			}
			switch state {
			case camera.DriverRestart:
				a.notice("WinUSB", t("请重启 Windows 后重试。", "Restart Windows and retry."))
			case camera.DriverReady:
				a.startService()
			default:
				a.setup.status.Set("cancelled")
			}
		}
	})
}
func (a *studio) activate() {
	w := a.setup
	a.installTask(activating, func(report func(camera.Progress)) func() {
		result, err := a.device.Activate(camera.Progress{}, report)
		if err == nil && result.State != camera.Installed {
			err = camera.ErrActivation
		}
		return func() {
			if errors.Is(err, camera.ErrInterfaceUnavailable) {
				w.status.Set("busy")
				return
			}
			if err != nil {
				w.status.Set("interrupted")
				w.waitRemoval = true
				a.installError(err)
				a.monitor(service)
				return
			}
			w.activated = true
			a.flow.Set(complete)
		}
	})
}
