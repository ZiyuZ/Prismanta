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

func (a *studio) chooseLUTs(l lang) {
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
			if n := a.addLUTs(l, batch); n > 0 {
				c.Toast(fmt.Sprintf(l.t("已导入 %d 个 LUT", "Imported %d LUTs"), n))
			}
		})
	}()
}

func (a *studio) addLUTs(l lang, batch []film.LUT) int {
	added, err := film.NewLUTs(a.lutEntries(), batch)
	if err != nil {
		ui.Current().Toast(importMessage(l, err))
		return 0
	}
	if len(added) == 0 {
		ui.Current().Toast(l.t("所选 LUT 已在库中", "Already in My LUTs"))
		return 0
	}
	first := a.nextID
	a.appendLUTs(added)
	a.lutFilter.clear()
	a.lutIndex.Set(first)
	a.lastLUT.Set(true)
	return len(added)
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
			c.Toast(l.t("已导出收藏的 LUT", "Favorite LUTs exported"))
		})
	}()
}
