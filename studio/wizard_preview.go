package main

import (
	"time"

	"github.com/ZiyuZ/Prismanta/studio/camera"
	"github.com/ZiyuZ/Prismanta/studio/release"
	"github.com/egoist/mygo/ui"
)

// Presentation data only: no detector, volume root, firmware bytes or device.
func (a *studio) previewConnectCard(reader bool) {
	version := a.firmware.Peek()
	if version == "" {
		version = release.Version
	}
	w := a.setup
	d := &camera.Deployment{Target: camera.Volume{Drive: "SD"}, Version: version}
	if w.intent == intentManageCard {
		d.Existing, d.Update = true, true
		d.Preferences = ui.Untrack(a.prefs.value)
		d.Installed = "0.2.1"
		d.Backup, d.CanRollback, d.CanPause = "0.2.0", true, true
		d.LastBoot, d.BootVersion = "ok", d.Installed
	}
	a.showReview(d, reader)
}

func (a *studio) previewPrepareResources() {
	w := a.setup
	w.generation++
	token := w.generation
	w.resourceErr.Set("")
	var elapsed time.Duration
	const dlDur = 1500 * time.Millisecond
	if w.resourcePhase.Peek() == "error" {
		elapsed = dlDur * time.Duration(w.transferred.Peek().Done) / 100655
	} else {
		w.transferred.Set(camera.Progress{Total: 100655})
	}
	w.resourcePhase.Set("downloading")
	a.flow.Set(prepareResources)
	const buildDur = 600 * time.Millisecond
	ui.OnFrame(func(frame ui.Frame) bool {
		if a.setup != w || w.generation != token || a.flow.Peek() != prepareResources {
			return false
		}
		elapsed += frame.Delta
		if elapsed < dlDur {
			w.transferred.Set(camera.Progress{Done: int(100655 * elapsed / dlDur), Total: 100655})
			return true
		}
		if elapsed < dlDur+buildDur {
			if w.resourcePhase.Peek() != "building" {
				w.resourcePhase.Set("building")
			}
			b := elapsed - dlDur
			w.transferred.Set(camera.Progress{Done: min(100, int(100*b/buildDur)), Total: 100})
			return true
		}
		w.resourcePhase.Set("")
		if w.resourceAfter != nil {
			after := w.resourceAfter
			w.resourceAfter = nil
			after(nil)
		}
		return false
	})
}

// Drive the existing task panel on the view clock in dry-run mode. Never call
// real device or filesystem workers.
func (a *studio) previewTask(task installOperation) {
	w := a.setup
	w.transferred.Set(camera.Progress{})
	w.task.Set(task)
	var elapsed time.Duration
	ui.OnFrame(func(frame ui.Frame) bool {
		if a.setup != w || w.task.Peek() != task {
			return false
		}
		elapsed += frame.Delta
		duration := 850 * time.Millisecond
		switch task {
		case activating, deploying, stagingLoader, stagingRestore, stagingOfficial, preparingBody:
			duration = 1600 * time.Millisecond
			w.transferred.Set(camera.Progress{Done: min(100, int(100*elapsed/duration)), Total: 100})
		}
		if elapsed < duration {
			return true
		}
		w.task.Set(idle)
		switch task {
		case activating:
			w.activated = true
			a.flow.Set(complete)
		case preparingBody:
			w.body = camera.BodyState{Kind: camera.BodyStock, StockVersion: 0x0150, KeyState: "stock", HookState: "stock"}
			a.flow.Set(cameraUpdate)
		case ejecting:
			a.afterEject()
		case cleaning:
			w.cleaned = true
			if w.plan != nil {
				w.plan.StagedPackage = false
			}
			if a.flow.Peek() == cleanupCard {
				a.flow.Set(complete)
			} else {
				a.flow.Set(manageCard)
			}
		case stagingLoader:
			if w.plan != nil {
				w.plan.StagedPackage = true
			}
			a.previewTask(ejecting)
		case stagingOfficial:
			if w.reader {
				a.flow.Set(cameraUpdate)
			} else {
				a.previewTask(ejecting)
			}
		case stagingRestore:
			w.archive = "PRISM-backup-" + time.Now().Format("20060102-150405")
			if w.plan != nil {
				w.plan.StagedPackage = true
			}
			a.previewTask(ejecting)
		case deploying:
			if w.persistent {
				a.previewTask(stagingLoader)
				return false
			}
			a.finishCardTask(nil)
		default:
			switch task {
			case removing:
				w.archive = "PRISM-backup-" + time.Now().Format("20060102-150405")
			case rollingBack, toggling:
				w.cardAction = task
			}
			a.finishCardTask(nil)
		}
		return false
	})
}
