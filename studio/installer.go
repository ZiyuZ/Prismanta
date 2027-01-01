package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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
	chooseAction
	connect
	review
	manageCard
	restoreReview
	officialVersion
	officialReview
	prepareResources
	eject
	shortcut
	service
	driver
	cameraUpdate
	cleanupCard
	cardWritten
	complete
)

type installOperation int

const (
	idle installOperation = iota
	deploying
	stagingLoader
	stagingRestore
	stagingOfficial
	cleaning
	removing
	toggling
	rollingBack
	ejecting
	binding
	activating
	preparingBody
)

type installation struct {
	trace                                           []string
	lastService                                     camera.ServiceState
	intent                                          wizardIntent
	task                                            *ui.Signal[installOperation]
	transferred                                     *ui.Signal[camera.Progress]
	image                                           *ui.Signal[[]byte]
	plan                                            *camera.Deployment
	backup                                          *ui.Signal[bool]
	selection, configuration                        *ui.Signal[int]
	status                                          *ui.Signal[string]
	reader, waitRemoval, activated                  bool
	reactivating                                    bool
	persistent, restoring, restoreStageKey, cleaned bool
	bodyAlreadyPersistent                           bool
	body                                            camera.BodyState
	localPkgs                                       *camera.LocalPackages
	official                                        *camera.OfficialFirmware
	resourcePhase, resourceErr                      *ui.Signal[string]
	resourceCancel                                  context.CancelFunc
	resourceAfter                                   func(*camera.LocalPackages)
	resourceBack                                    step
	archive                                         string
	cardAction                                      installOperation
	ejectErr                                        error
	initialPreset                                   int
	updatedLUTs                                     int
	generation                                      int
}

func newInstallation() *installation {
	return &installation{
		task: ui.NewSignal(idle), transferred: ui.NewSignal(camera.Progress{}),
		backup: ui.NewSignal(true), selection: ui.NewSignal(featuredPreset), configuration: ui.NewSignal(0),
		status: ui.NewSignal(""), image: ui.NewSignalFunc[[]byte](nil, nil),
		resourcePhase: ui.NewSignal(""), resourceErr: ui.NewSignal(""),
	}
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
	if a.setup != nil && a.setup.resourceCancel != nil {
		a.setup.resourceCancel()
	}
	a.setup = newInstallation()
	a.flow.Set(chooseAction)
}

func (a *studio) beginIntent(intent wizardIntent) {
	if a.writing {
		return
	}
	if a.setup != nil && a.setup.resourceCancel != nil {
		a.setup.resourceCancel()
	}
	w := newInstallation()
	w.intent = intent
	a.setup = w
	switch intent {
	case intentOfficial:
		a.flow.Set(officialVersion)
	case intentInstallPersistent:
		w.persistent = true
		a.flow.Set(connect)
	case intentInstallRAM, intentManageCard:
		a.flow.Set(connect)
	case intentReactivate:
		w.reactivating = true
		a.startService()
	case intentRestoreStock:
		w.restoring = true
		a.flow.Set(restoreReview)
	}
}

func (a *studio) persistenceBaseDir() string {
	if a.folder != "" {
		return a.folder
	}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, "Prismanta")
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Dir(exe)
	}
	return ""
}

func openExternalURL(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// A local build can change while waiting for a connection.
func (a *studio) prepareInstallation() func(camera.Detector) (*camera.Deployment, error) {
	image, folder, intent := a.setup.image.Peek(), a.folder, a.setup.intent
	return func(detect camera.Detector) (*camera.Deployment, error) {
		if intent == intentRestoreStock || intent == intentOfficial {
			vol, err := detect()
			if err != nil {
				return nil, err
			}
			return &camera.Deployment{Target: vol}, nil
		}
		if image == nil {
			var err error
			image, err = release.BundledFirmware(folder)
			if errors.Is(err, os.ErrNotExist) {
				return nil, release.ErrImage
			}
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
	if state != w.lastService {
		w.lastService = state
		w.record("usb=" + string(state))
	}
	w.status.Set(string(state))
	if a.dialog.Peek() != nil {
		return false
	}
	switch state {
	case camera.NeedsDriver:
		a.flow.Set(driver)
	case camera.WinUSB:
		if w.restoring {
			a.prepareRestoreBody()
		} else if w.persistent {
			a.preparePersistentBody()
		} else {
			a.activate()
		}
	default:
		return false
	}
	return true
}

func (a *studio) installError(err error) {
	t := lang(a.english.Peek()).t
	msg := err.Error()
	report := a.installReport(err)
	if a.setup != nil {
		a.setup.record("failed=" + stepNames[a.flow.Peek()])
	}
	switch {
	case errors.Is(err, camera.ErrCleanup):
		msg = t("驱动证书清理失败，请按照 WinUSB 文档检查 Windows 证书存储。", "Driver certificate cleanup failed. Check Windows certificate stores as described in the WinUSB guide.")
	case errors.Is(err, camera.ErrActivation):
		msg = t("机身版本或状态不匹配。请确认原厂固件为 V1.5，断开 USB 并重新装入电池后重试。", "Unexpected firmware or camera state. Check for stock V1.5, disconnect USB, remove and reinsert the battery, then retry.")
		a.paused(msg, report, a.cancel(), action{t("查看原厂版本", "Check firmware version"), func() { a.beginIntent(intentOfficial) }})
		return
	case errors.Is(err, camera.ErrUpdatePresent):
		msg = t("卡根目录已有固件文件。请先移走其他升级包，或换一张已用相机格式化的卡。", "A firmware file is already on the card. Move it off the card or use another camera-formatted card.")
	case a.flow.Peek() == service && (errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) || errors.Is(err, camera.ErrTimeout)):
		msg = t("相机响应不完整。请保持 USB 连接，关机后按住 Fn4 + WB + DISP 开机。Studio 将重新检查进度。", "The camera response was incomplete. Keep USB connected and turn off the camera. Hold Fn4 + WB + DISP while switching on. Studio will check progress again.")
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
	case errors.Is(err, camera.ErrLibraryFull):
		msg = lang(a.english.Peek()).libraryLimitMessage()
	case errors.Is(err, camera.ErrFavorites):
		msg = t("所选固件不支持胶片收藏，请使用 Studio 随附的固件。", "Film favorites require the firmware bundled with Studio.")
	case errors.Is(err, camera.ErrInstall), errors.Is(err, camera.ErrInvalid):
		msg = t("无法识别存储卡上的固件、更新包或资源库，未覆盖现有配置。", "Unrecognized firmware, update package or library. Existing settings were preserved.")
	}
	a.paused(msg, report, action{t("知道了", "OK"), nil})
}
func (a *studio) chooseReader() {
	if !a.setup.intent.allowsReader() || a.flow.Peek() != connect || a.dryRun {
		return
	}
	a.chooseSource(&mygo.OpenDialogOptions{Directory: true, Title: lang(a.english.Peek()).t(
		"选择存储卡根目录", "Select the SD card root")})
}
func (a *studio) pickFirmware() {
	a.chooseSource(&mygo.OpenDialogOptions{Title: release.File, Filters: []mygo.FileFilter{{Name: "Prismanta", Extensions: []string{"bin"}}}})
}

// A nil dialog selects the current bundled build without opening a picker.
func (a *studio) chooseSource(opts *mygo.OpenDialogOptions) {
	w, c := a.setup, ui.Current()
	current, prepare := a.installationStep(), a.prepareInstallation()
	previous, reader := w.plan, w.reader
	directory := opts != nil && opts.Directory
	folder := a.folder
	if opts != nil {
		opts.Parent = a.window
	}
	go func() {
		var err error
		var paths []string
		if opts != nil {
			paths, err = mygo.Dialog.Open(*opts)
		}
		var plan *camera.Deployment
		var image []byte
		if opts == nil {
			image, err = release.BundledFirmware(folder)
		} else if err == nil && len(paths) > 0 {
			if directory {
				plan, err = prepare(camera.Reader(paths[0]))
			} else {
				image, err = release.ReadFirmware(paths[0])
			}
		}
		if err == nil && previous != nil && image != nil {
			plan, err = previous.WithImage(image)
		}
		c.Post(func() {
			if !current() || a.writing || w.task.Peek() != idle {
				return
			}
			switch {
			case directory && errors.Is(err, release.ErrImage):
				w.status.Set("no-image")
				return
			case err != nil:
				a.installError(err)
				if directory {
					w.status.Set("error")
					return
				}
			case plan != nil:
				if opts == nil {
					w.image.Set(nil)
				} else if image != nil {
					w.image.Set(image)
				}
				a.showReview(plan, directory || reader)
				if image != nil {
					// The review step didn't change, but the version and available
					// actions must reflect the replacement image.
					a.reload.Set(a.reload.Peek() + 1)
				}
				return
			case image != nil:
				w.image.Set(image)
			}
			if a.flow.Peek() == connect {
				w.status.Set("")
				a.monitor(connect)
			}
		})
	}()
}

// Ensure locally built persistence & restore packages exist under the user's
// Prismanta directory. If already cached, runs `after` immediately with zero
// UI interruption; otherwise transitions to prepareResources and downloads the
// official Panasonic G100D V1.5 firmware automatically.
func (a *studio) ensureLocalPackages(back step, after func(*camera.LocalPackages)) {
	if a.writing {
		return
	}
	w := a.setup
	if a.dryRun {
		w.resourceBack = back
		w.resourceAfter = after
		a.previewPrepareResources()
		return
	}
	baseDir := a.persistenceBaseDir()
	if pkgs, err := camera.LoadLocalPackages(baseDir); err == nil {
		w.localPkgs = pkgs
		after(pkgs)
		return
	}
	w.resourceBack = back
	w.resourceAfter = after
	w.resourceErr.Set("")
	w.resourcePhase.Set("downloading")
	w.transferred.Set(camera.Progress{})
	a.flow.Set(prepareResources)
	a.startResourceDownload()
}

func (a *studio) cancelResourcePreparation() {
	w := a.setup
	if w.resourceCancel != nil {
		w.resourceCancel()
		w.resourceCancel = nil
	}
	w.generation++
	w.resourcePhase.Set("")
	w.resourceErr.Set("")
	if w.resourceBack != desktop {
		a.flow.Set(w.resourceBack)
		return
	}
	a.openInstaller()
}

func (a *studio) startResourceDownload() {
	w, c := a.setup, ui.Current()
	if w.resourceCancel != nil {
		w.resourceCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.resourceCancel = cancel
	w.generation++
	token := w.generation
	w.resourceErr.Set("")
	w.resourcePhase.Set("downloading")
	w.transferred.Set(camera.Progress{})
	tmpZip := filepath.Join(a.persistenceBaseDir(), "persistence", "G100DV15.zip")

	go func() {
		defer cancel()
		err := camera.DownloadOfficialFirmware(ctx, tmpZip, func(p camera.Progress) {
			c.Post(func() {
				if a.setup == w && w.generation == token && a.flow.Peek() == prepareResources {
					w.transferred.Set(p)
				}
			})
		})
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return
			}
			c.Post(func() {
				if a.setup != w || w.generation != token || a.flow.Peek() != prepareResources {
					return
				}
				w.resourcePhase.Set("error")
				w.resourceErr.Set(err.Error())
			})
			return
		}
		c.Post(func() {
			if a.setup == w && w.generation == token && a.flow.Peek() == prepareResources {
				a.prepareResourceFile(tmpZip, true)
			}
		})
	}()
}

func (a *studio) pickOfficialFirmwareFile() {
	w, c := a.setup, ui.Current()
	t := lang(a.english.Peek()).t
	token := w.generation
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  a.window,
			Title:   t("选择松下官方固件 (G100DV15.zip 或 G100DV15.bin)", "Select official Panasonic firmware (G100DV15.zip or G100DV15.bin)"),
			Filters: []mygo.FileFilter{{Name: "LUMIX G100D V1.5", Extensions: []string{"zip", "bin"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		c.Post(func() {
			if a.setup == w && w.generation == token && a.flow.Peek() == prepareResources {
				a.prepareResourceFile(paths[0], false)
			}
		})
	}()
}

func (a *studio) prepareResourceFile(path string, downloaded bool) {
	w, c := a.setup, ui.Current()
	if w.resourceCancel != nil {
		w.resourceCancel()
		w.resourceCancel = nil
	}
	current := a.installationStep()
	w.resourceErr.Set("")
	w.resourcePhase.Set("building")
	w.transferred.Set(camera.Progress{Total: 100})
	baseDir := a.persistenceBaseDir()
	go func() {
		var pkgs *camera.LocalPackages
		var official *camera.OfficialFirmware
		var err error
		if w.intent == intentOfficial {
			official, err = camera.ReadOfficialFirmware(path)
		} else {
			pkgs, err = camera.BuildLocalPackagesFromFile(baseDir, path, func(p camera.Progress) {
				c.Post(func() {
					if current() {
						w.transferred.Set(p)
					}
				})
			})
		}
		if downloaded {
			_ = os.Remove(path)
		}
		c.Post(func() {
			if !current() {
				return
			}
			if err != nil {
				msg := err.Error()
				if errors.Is(err, camera.ErrInvalid) {
					msg = lang(a.english.Peek()).t("请使用松下原版 G100DV15.zip 或 G100DV15.bin。", "Use Panasonic’s original G100DV15.zip or G100DV15.bin.")
				}
				w.resourceErr.Set(msg)
				w.resourcePhase.Set("error")
				return
			}
			w.official, w.localPkgs = official, pkgs
			w.resourcePhase.Set("")
			if after := w.resourceAfter; after != nil {
				w.resourceAfter = nil
				after(pkgs)
			}
		})
	}()
}

func (a *studio) prepareOfficial() {
	w := a.setup
	w.resourceBack = officialVersion
	w.resourceAfter = func(*camera.LocalPackages) { w.status.Set(""); a.flow.Set(connect) }
	if a.dryRun {
		a.previewPrepareResources()
		return
	}
	a.flow.Set(prepareResources)
	a.startResourceDownload()
}

func (a *studio) officialDetector() camera.Detector {
	if a.setup.reader {
		return camera.Reader(a.setup.plan.Target.Drive)
	}
	return a.detect
}

func (a *studio) stageOfficial() {
	w := a.setup
	detect := a.officialDetector()
	a.installTask(stagingOfficial, func(report func(camera.Progress)) func() {
		err := w.official.Stage(detect, w.plan.Target, report)
		return func() {
			if err != nil {
				a.installError(err)
				return
			}
			w.official = nil
			if w.reader {
				a.flow.Set(cameraUpdate)
			} else {
				a.ejectCamera()
			}
		}
	})
}

func (a *studio) cleanOfficial() {
	w := a.setup
	detect := a.officialDetector()
	a.installTask(cleaning, func(_ func(camera.Progress)) func() {
		err := camera.CleanOfficialPackage(detect, w.plan.Target)
		return func() {
			if err != nil {
				t := lang(a.english.Peek()).t
				a.notice(t("未清理升级文件", "Update file left untouched"), t("请按原方式连接同一张卡。只会删除已校验的松下原厂升级文件。", "Reconnect the same card using the original connection. Only the verified Panasonic update file can be removed."))
				return
			}
			w.cleaned = true
			a.flow.Set(complete)
		}
	})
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
	if a.dryRun {
		a.previewTask(task)
		return
	}
	c, w := ui.Current(), a.setup
	a.writing = true
	w.generation++
	token := w.generation
	w.transferred.Set(camera.Progress{})
	w.record("start=" + operationNames[task])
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
			if p := w.transferred.Peek(); p.Total > 0 {
				w.record(fmt.Sprintf("progress=%d/%d", p.Done, p.Total))
			}
			w.task.Set(idle)
			done()
		})
	}()
}

const (
	featuredPreset = int(film.FeaturedLUTs)
	allPreset      = int(film.AllLUTs)
	customPreset   = allPreset + 1
)

func (a *studio) showReview(plan *camera.Deployment, reader bool) {
	w := a.setup
	if reader && !w.intent.allowsReader() {
		a.installError(camera.ErrTarget)
		return
	}
	w.plan, w.reader = plan, reader
	w.updatedLUTs = 0
	if w.intent == intentOfficial {
		a.flow.Set(officialReview)
		return
	}
	w.cleaned = false
	w.configuration.Set(0)
	featured, all := true, true
	for _, v := range a.slots {
		on := v.included.Peek()
		featured = featured && on == (v.Featured || v.favorite.Peek())
		all = all && on
	}
	list := a.lutEntries()
	switch {
	case featured && film.FeaturedLUTs.Matches(list, len(a.community)):
		w.initialPreset = featuredPreset
	case all && film.AllLUTs.Matches(list, len(a.community)):
		w.initialPreset = allPreset
	default:
		w.initialPreset = customPreset
	}
	w.selection.Set(w.initialPreset)
	switch w.intent {
	case intentRestoreStock:
		a.startFactoryRestore()
	case intentManageCard:
		a.flow.Set(manageCard)
	default:
		a.flow.Set(review)
	}
}

func (a *studio) installShelf() film.Shelf {
	s := a.entries()
	choice := a.setup.selection.Get()
	if choice != a.setup.initialPreset {
		for i, e := range s.Films {
			s.Films[i].Excluded = choice != allPreset && !e.Favorite && !a.slots[e.Name].Featured
		}
		s.LUTs = film.LUTPreset(choice).Select(s.LUTs)
	}
	return s
}

func (a *studio) deploy() {
	a.setup.persistent = false
	a.deployCard(nil)
}

func (a *studio) startPersistentInstall() {
	w := a.setup
	w.intent = intentInstallPersistent
	w.persistent = true
	w.restoring = false
	a.ensureLocalPackages(review, func(pkgs *camera.LocalPackages) {
		if w.plan != nil && w.plan.Existing && !w.plan.Corrupted && w.plan.Installed != "" && !w.plan.Update && w.plan.LUTUpdates() == 0 && w.configuration.Peek() == 0 {
			a.stageLoaderPackage(pkgs)
			return
		}
		a.deployCard(pkgs)
	})
}

func (a *studio) deployCard(pkgs *camera.LocalPackages) {
	t := lang(a.english.Peek()).t
	w := a.setup
	if w.intent == intentManageCard && !w.plan.Existing {
		a.installError(camera.ErrInstall)
		return
	}
	reset := w.plan.Existing && w.configuration.Peek() == 1
	english, backup := a.english.Peek(), w.backup.Peek()
	var shelf film.Shelf
	if !w.plan.Existing {
		shelf = a.installShelf()
	} else if !reset && w.plan.LUTUpdates() > 0 {
		// Pass only the saved baseline, never the editor's unsynced changes.
		shelf = a.saved.Peek()
	}
	a.installTask(deploying, func(report func(camera.Progress)) func() {
		var saved film.Shelf
		var err error
		if reset {
			saved, err = w.plan.RestoreDefaults(english, backup, report)
		} else {
			saved, err = w.plan.Commit(shelf, backup, report)
		}
		if err != nil {
			return func() { a.finishCardTask(err) }
		}
		var saveErr error
		if saved.CameraStamp != "" {
			saveErr = a.saveLocal(saved)
		}
		return func() {
			if !reset {
				w.updatedLUTs = w.plan.LUTUpdates()
			}
			if saved.CameraStamp != "" {
				if reset {
					a.resetPreview()
				}
				if !w.plan.Existing || reset {
					a.useCamera(saved)
				}
				a.saved.Set(saved)
				a.localSaveFailed = saveErr != nil
				if saveErr != nil {
					a.notice(t("无法保存本机配置", "Could not save local settings"), saveErr.Error())
				}
			}
			if pkgs != nil {
				a.stageLoaderPackage(pkgs)
				return
			}
			a.finishCardTask(nil)
		}
	})
}

func (a *studio) stageLoaderPackage(pkgs *camera.LocalPackages) {
	w := a.setup
	detect := a.detect
	target := w.plan.Target
	enable := w.plan.Disabled
	a.installTask(stagingLoader, func(report func(camera.Progress)) func() {
		var err error
		if enable {
			err = w.plan.SetEnabled(true)
		}
		if err == nil {
			err = camera.StagePackage(detect, target, pkgs.LoaderPath, pkgs.LoaderSpec, report)
		}
		return func() {
			if err == nil {
				w.plan.Disabled = false
				w.plan.StagedPackage = true
			}
			a.finishCardTask(err)
		}
	})
}

func (a *studio) startFactoryRestore() {
	w := a.setup
	w.restoring = true
	w.restoreStageKey = !a.dryRun && !camera.HasLocalKey(a.persistenceBaseDir())
	a.ensureLocalPackages(restoreReview, func(pkgs *camera.LocalPackages) {
		detect := a.detect
		target := w.plan.Target
		a.installTask(stagingRestore, func(report func(camera.Progress)) func() {
			archive, err := camera.StageFactoryRestore(detect, target, pkgs.RestorePath, pkgs.RestoreSpec, report)
			return func() {
				w.archive = archive
				if err != nil && archive != "" {
					t := lang(a.english.Peek()).t
					a.openInstaller()
					a.notice(t("恢复文件写入失败", "Could not stage restore files"), t("请勿继续机身升级。原配置和资源保留在存储卡目录 ", "Do not start the camera update. Settings and resources are in the card folder ")+archive+"\n"+err.Error())
					return
				}
				if err == nil {
					w.plan.StagedPackage = true
				}
				a.finishCardTask(err)
			}
		})
	})
}

func (a *studio) finishCameraUpdate() {
	if a.setup.restoring || a.setup.intent == intentOfficial {
		a.flow.Set(cleanupCard)
	} else {
		a.flow.Set(complete)
	}
}

func (a *studio) cleanupRestoreCard() {
	w := a.setup
	t := lang(a.english.Peek()).t
	a.installTask(cleaning, func(_ func(camera.Progress)) func() {
		err := camera.ErrMissing
		if a.detect != nil && w.plan != nil && w.localPkgs != nil {
			err = camera.CleanRestorePackage(a.detect, w.plan.Target, w.localPkgs.RestoreSpec)
		}
		return func() {
			if errors.Is(err, camera.ErrMissing) || errors.Is(err, camera.ErrTarget) || errors.Is(err, camera.ErrInvalid) {
				a.notice(t("未清理恢复文件", "Restore file left untouched"),
					t("请将原存储卡装回相机，以 PC (Storage) 模式重新连接。仅清理本次写入的恢复文件。也可选择「稍后清理」。",
						"Reconnect the camera in PC (Storage) mode with the original card. Only the verified restore file can be removed. You can also choose Clean up later."))
				return
			}
			if err != nil {
				a.installError(err)
				return
			}
			w.cleaned = true
			if w.plan != nil {
				w.plan.StagedPackage = false
			}
			a.flow.Set(complete)
		}
	})
}

func (a *studio) cleanStagedOnCard() {
	w := a.setup
	t := lang(a.english.Peek()).t
	a.confirmDestructive(t("清理更新包？", "Remove update package?"), w.plan.Target.Drive+"   G100DV15.bin\n\n"+
		t("确认已完成机身升级或恢复后再删除。", "Delete this file only after the camera update or restore has finished."),
		action{t("确认删除", "Delete"), a.removeStagedOnCard})
}

func (a *studio) removeStagedOnCard() {
	w := a.setup
	a.installTask(cleaning, func(_ func(camera.Progress)) func() {
		err := w.plan.CleanStaged()
		return func() {
			if err != nil {
				a.installError(err)
				return
			}
			w.plan.StagedPackage = false
			a.flow.Set(manageCard)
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
	w := a.setup
	switch {
	case err != nil:
		a.installError(err)
		a.openInstaller()
	case w.reader:
		a.flow.Set(complete)
	case w.intent == intentManageCard && w.archive == "" && w.cardAction == idle:
		a.flow.Set(cardWritten)
	default:
		a.ejectCamera()
	}
}

func (a *studio) ejectCamera() {
	w := a.setup
	a.installTask(ejecting, func(report func(camera.Progress)) func() {
		err := a.device.Eject(w.plan.Target.Root, report)
		return func() {
			w.ejectErr = err
			if err != nil {
				a.flow.Set(eject)
				a.reload.Set(a.reload.Peek() + 1)
				return
			}
			a.afterEject()
		}
	})
}

func (a *studio) afterEject() {
	w := a.setup
	switch {
	case w.restoring && w.restoreStageKey:
		a.startService()
	case w.restoring || w.intent == intentOfficial:
		a.flow.Set(cameraUpdate)
	case w.reactivating:
		a.startService()
	case w.persistent:
		if w.plan != nil && w.plan.Existing {
			a.startService()
		} else {
			a.flow.Set(shortcut)
		}
	case w.intent == intentManageCard || w.archive != "" || w.cardAction != idle || w.plan.Disabled:
		a.flow.Set(complete)
	case w.plan.Existing:
		a.startService()
	default:
		a.flow.Set(shortcut)
	}
}

func (a *studio) reactivate() {
	w := a.setup
	w.intent = intentReactivate
	w.reactivating, w.persistent, w.restoring, w.activated = true, false, false, false
	if a.flow.Peek() == review || a.flow.Peek() == manageCard {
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

func (a *studio) restoreViaService() {
	a.setup.restoreStageKey = true
	a.startService()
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
			a.setup.record("driver=" + string(state))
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
			if result.State != "" {
				w.record(fmt.Sprintf("activation=%s progress=%d/%d", result.State, result.Progress.Done, result.Progress.Total))
			}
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

func (a *studio) prepareRestoreBody() {
	w := a.setup
	var pubKey []byte
	if w.localPkgs != nil {
		pubKey = w.localPkgs.PublicKeyLE
	}
	a.installTask(preparingBody, func(report func(camera.Progress)) func() {
		body, err := a.device.InspectBody(pubKey)
		if err != nil {
			return func() { a.handleServiceFailure(err) }
		}
		if body.StockVersion != 0x0150 {
			return func() {
				w.body = body
				a.handleServiceFailure(camera.ErrActivation)
			}
		}
		res, stageErr := a.device.StagePublicKeyForRestore(pubKey, report)
		if stageErr != nil {
			return func() {
				w.body = body
				a.handleServiceFailure(stageErr)
			}
		}
		if res.State != camera.Installed {
			return func() {
				w.body = body
				a.handleServiceFailure(camera.ErrActivation)
			}
		}
		return func() {
			w.body = body
			a.flow.Set(cameraUpdate)
		}
	})
}

func (a *studio) preparePersistentBody() {
	w := a.setup
	var pubKey []byte
	if w.localPkgs != nil {
		pubKey = w.localPkgs.PublicKeyLE
	}
	a.installTask(preparingBody, func(report func(camera.Progress)) func() {
		body, err := a.device.InspectBody(pubKey)
		if err != nil {
			return func() { a.handleServiceFailure(err) }
		}
		if body.Kind == camera.BodyPersistent {
			return func() {
				w.body = body
				w.bodyAlreadyPersistent = true
				a.flow.Set(complete)
			}
		}
		if body.StockVersion != 0x0150 || body.Kind == camera.BodyForeign {
			return func() {
				w.body = body
				a.handleServiceFailure(camera.ErrActivation)
			}
		}
		if body.NeedsKeyStaging() {
			res, stageErr := a.device.StagePublicKey(pubKey, report)
			if stageErr != nil {
				return func() {
					w.body = body
					a.handleServiceFailure(stageErr)
				}
			}
			if res.State != camera.Installed {
				return func() {
					w.body = body
					a.handleServiceFailure(camera.ErrActivation)
				}
			}
		}
		return func() {
			w.body = body
			a.flow.Set(cameraUpdate)
		}
	})
}

func (a *studio) handleServiceFailure(err error) {
	w := a.setup
	if errors.Is(err, camera.ErrInterfaceUnavailable) {
		w.status.Set("busy")
		return
	}
	w.status.Set("interrupted")
	w.waitRemoval = true
	a.installError(err)
	a.monitor(service)
}
