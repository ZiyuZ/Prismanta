package main

import (
	"encoding/json"
	"os"

	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/internal/fileio"
	"github.com/egoist/mygo/ui"
)

type settings struct {
	Started, English bool
	ShowWelcome      bool
	Dark             *bool
	ManualUpdates    bool
	Downloads        map[string]int `json:",omitempty"`
}

func loadSettings(path string, en bool) settings {
	s := settings{English: en}
	if path != "" {
		if b, err := os.ReadFile(path + ".ui"); err == nil {
			_ = json.Unmarshal(b, &s)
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
		a.saved.Set(s)
		a.prefs.language.Set(option(en))
	}
	a.english.Set(en)
	a.settings.English = en
	a.storeSettings()
}
func (a *studio) start(l launch) {
	st := l.start
	if st == desktop && l.page == 0 && (!a.settings.Started || a.settings.ShowWelcome) {
		st = welcome
	}
	if st == connect {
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
	a.settings.Started = true
	a.storeSettings()
}
func (a *studio) resetShelf() {
	t := lang(a.english.Peek()).t
	a.ask(t("恢复默认资源与偏好？", "Restore library and preferences?"), t("恢复精选资源、初始顺序和机身偏好。保留自定义 LUT 和机身的颗粒、黑柔、光晕设置。同步后生效。", "Restore the featured library, original order and camera preferences. Imported LUTs and the camera’s grain, diffusion and halation settings are kept. Sync to apply."), a.cancel(), action{t("恢复默认", "Restore defaults"), func() {
		s, err := film.Defaults(a.english.Peek())
		if err != nil {
			a.notice("Prismanta", err.Error())
			return
		}
		for _, v := range a.lutEntries() {
			if v.Custom != nil {
				v.Excluded, v.Quick = true, false
				s.LUTs = append(s.LUTs, v)
			}
		}
		if s.Equal(a.entries()) {
			ui.Current().Toast(t("当前已是默认设置", "Already using defaults"))
			return
		}
		a.useCamera(s)
		ui.Current().Toast(t("已恢复默认设置", "Defaults restored"))
	}})
}
