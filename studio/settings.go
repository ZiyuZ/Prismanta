package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/internal/fileio"
	"github.com/ZiyuZ/Prismanta/studio/release"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type settings struct {
	Started, English bool
	ShowWelcome      bool
	Dark             *bool
	ManualUpdates    bool
	UpdateSource     release.Options
	Downloads        map[string]int           `json:",omitempty"`
	Rankings         map[string]film.Rankings `json:",omitempty"`
	DownloadsUpdated int64                    `json:",omitempty"`
}

// Limit removal to Studio's settings files. Other tools keep backups here too.
func clearStudioConfig(path string) error {
	if path == "" {
		return os.ErrInvalid
	}
	for _, file := range []string{filepath.Join(filepath.Dir(path), "studio.json"), path + ".ui", path} {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func resetPrompt(l lang) (string, string) {
	return l.t("清空 Studio 本地配置？", "Clear local Studio settings?"),
		l.t("将删除资源库配置、导入记录、同步记录和所有偏好，丢弃未同步的更改，并返回欢迎页。此操作无法撤销。原始文件和相机上的内容不受影响。",
			"Clear the library, import and sync history, and all preferences, then return to Welcome. Unsynced changes will be lost. This cannot be undone. Original files and camera contents are unaffected.")
}

func resetBeforeLaunch(path string, l lang) bool {
	title, detail := resetPrompt(l)
	answer, err := mygo.Dialog.Message(mygo.MessageOptions{
		Type: mygo.MessageWarning, Title: "Prismanta Studio", Message: title, Detail: detail,
		Buttons:       []string{l.t("清空配置", "Clear settings"), l.t("取消", "Cancel")},
		DefaultButton: 1, CancelButton: 1,
	})
	if err == nil {
		if answer.Button != 0 {
			return false
		}
		err = clearStudioConfig(path)
	}
	if err != nil {
		mygo.Dialog.Error("Prismanta Studio", err.Error())
		return false
	}
	return true
}

func (a *studio) resetStudio() {
	l := lang(a.english.Peek())
	title, detail := resetPrompt(l)
	a.ask(title, detail, a.cancel(), action{l.t("清空并重启", "Clear and restart"), func() {
		if err := clearStudioConfig(a.path); err != nil {
			a.notice(l.t("无法清空本地配置", "Could not clear settings"), err.Error())
			return
		}
		a.closing = true
		mygo.App.Relaunch("--welcome")
	}})
}

func loadSettings(path string, en bool) settings {
	s := settings{English: en}
	if path != "" {
		if b, err := os.ReadFile(path + ".ui"); err == nil {
			_ = json.Unmarshal(b, &s)
			if s.UpdateSource.Route < release.Auto || s.UpdateSource.Route > release.Custom {
				s.UpdateSource = release.Options{Route: release.Direct}
			}
		}
	}
	return s
}
func (a *studio) storeSettings() {
	if a.path == "" {
		return
	}
	b, _ := json.Marshal(a.settings)
	if err := fileio.WriteFile(a.path+".ui", b); err != nil {
		a.notice(lang(a.english.Peek()).t("保存偏好失败", "Could not save preferences"), err.Error())
	}
}

// Both switches present the inverse of a stored option. Persist only a
// user's edit, so rebuilding the page never rewrites the settings file.
func (a *studio) invertedSetting(label string, value *bool) {
	on := ui.NewSignal(!*value)
	ui.Switch(on, label).OnChange(func() {
		*value = !on.Peek()
		a.storeSettings()
	})
}

func (a *studio) toggleLanguage() {
	en := !a.english.Peek()
	if a.flow.Peek() == welcome && !a.settings.Started && !a.pending() && a.saved.Peek().CameraStamp == "" {
		s := a.saved.Peek()
		s.Preferences.English = en
		a.localSaveFailed = false
		a.saved.Set(s)
		a.prefs.language.Set(option(en))
	}
	a.english.Set(en)
	a.settings.English = en
	a.storeSettings()
}
func (a *studio) start(l launch) {
	a.dryRun = l.dryRun
	st := l.start
	if st == desktop && l.page == 0 && (!a.settings.Started || a.settings.ShowWelcome) {
		st = welcome
	}
	if st == chooseAction || st == connect {
		a.setup = newInstallation()
	}
	a.flow.Set(st)
}
func (a *studio) enterStudio() {
	if a.writing {
		return
	}
	a.setup = nil
	a.flow.Set(desktop)
	a.checkConnection()
	a.settings.Started = true
	a.storeSettings()
}
func (a *studio) resetShelf() {
	t := lang(a.english.Peek()).t
	detail := t("恢复精选胶片、默认 LUT 和机身偏好。「我的 LUT」中额外添加和导入的项目将被移除，原始文件不变。相机仅在同步后更新。",
		"Restore featured films, default LUTs and camera preferences. This removes added and imported entries from My LUTs. Original files are kept. The camera changes only after you sync.")
	a.ask(t("恢复默认资源与偏好？", "Restore library and preferences?"), detail, a.cancel(), action{t("恢复默认", "Restore defaults"), func() {
		s, err := film.Defaults(a.english.Peek())
		if err != nil {
			a.notice("Prismanta", err.Error())
			return
		}
		prev := a.saved.Peek()
		s.CameraStamp = prev.CameraStamp
		s.Pending = prev.Pending || !s.Equal(prev)
		if err := a.saveLocal(s); err != nil {
			a.notice(t("无法恢复默认设置", "Could not restore defaults"), err.Error())
			return
		}
		a.resetPreview()
		a.useCamera(s)
		a.localSaveFailed = false
		a.saved.Set(s)
		ui.Current().Toast(t("已恢复默认资源与偏好", "Library and preferences restored"))
	}})
}

func (a *studio) resetPreview() {
	a.look.Set(nil)
	a.gallery = nil
	a.lastLUT = false
	a.sample.Set(autoSample)
	a.local.Set(nil)
	a.compare.Set(false)
	a.wipe.Set(50)
}
