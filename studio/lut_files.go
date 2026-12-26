package main

import (
	"errors"
	"fmt"

	"github.com/ZiyuZ/Prismanta/studio/film"
	"github.com/ZiyuZ/Prismanta/studio/internal/fileio"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func importMessage(l lang, err error) string {
	t := l.t
	switch {
	case errors.Is(err, film.ErrTooLarge):
		return t("文件或数量超出限制，请分批导入", "Import limit exceeded. Try a smaller batch.")
	case errors.Is(err, film.ErrEmpty):
		return t("压缩包中没有 .cube 文件", "No .cube files in the archive")
	case errors.Is(err, film.ErrInvalid):
		return t("LUT 格式无效", "Invalid LUT") + " · " + err.Error()
	default:
		return t("无法导入 LUT", "Could not import LUTs") + " · " + err.Error()
	}
}

func (a *studio) chooseLUTs(l lang, clearFilter func()) {
	c := ui.Current()
	if a.importing.Peek() {
		return
	}
	a.importing.Set(true)
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.window, Multiple: true, Filters: []mygo.FileFilter{{Name: "LUT", Extensions: []string{"cube", "zip", "bin", "nlut"}}}})
		var batch []film.LUT
		if err == nil && len(paths) > 0 {
			batch, err = film.Import(paths)
		}
		c.Post(func() {
			a.importing.Set(false)
			if err != nil {
				c.Toast(importMessage(l, err))
				return
			}
			if len(paths) == 0 {
				return
			}
			added, err := film.NewLUTs(a.lutEntries(), batch)
			if err != nil {
				c.Toast(importMessage(l, err))
				return
			}
			if len(added) == 0 {
				c.Toast(l.t("没有可添加的新 LUT", "No new LUTs to add"))
				return
			}
			clearFilter()
			first := a.nextID
			a.appendLUTs(added)
			a.lutIndex.Set(first)
			c.Toast(fmt.Sprintf(l.t("已导入 %d 个 LUT", "Imported %d LUTs"), len(added)))
		})
	}()
}

func (a *studio) exportLUTs(l lang) {
	c := ui.Current()
	list := a.lutEntries()
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.window, DefaultPath: "PRISMLUT.BIN", Filters: []mygo.FileFilter{{Name: "NLUT", Extensions: []string{"bin", "nlut"}}}})
		if err == nil {
			if path == "" {
				return
			}
			err = fileio.WriteFile(path, film.QuickPack(list))
		}
		c.Post(func() {
			if err != nil {
				c.Toast(l.t("导出失败", "Export failed") + " · " + err.Error())
				return
			}
			c.Toast(l.t("已导出快捷 LUT", "Quick LUTs exported"))
		})
	}()
}
