package main

import "github.com/ZiyuZ/Prismanta/studio/release"

// Explicit user intent chosen at the start of the wizard.
type wizardIntent uint8

const (
	intentNone wizardIntent = iota
	intentInstallPersistent
	intentInstallRAM
	intentManageCard
	intentReactivate
	intentRestoreStock
	intentOfficial
)

func (i wizardIntent) allowsReader() bool { return i == intentManageCard || i == intentOfficial }

// No device access or transitions here. One snapshot supplies the step bar,
// content and buttons for the current page across both live and dry-run modes.
type wizardRoute uint8

const (
	hubRoute wizardRoute = iota
	installPersistentRoute
	installRAMRoute
	reactivateRoute
	updateRoute
	manageRoute
	repairRoute
	removeRoute
	restoreStockRoute
	officialRoute
)

type wizardPage struct {
	step
	intent                           wizardIntent
	route                            wizardRoute
	same, newer, disabled, canManage, restoreStageKey bool
}

func (w *installation) page(st step) wizardPage {
	p := wizardPage{step: st, intent: w.intent, disabled: w.cardDisabled(), restoreStageKey: w.restoreStageKey}
	d := w.plan
	if d != nil {
		p.same, p.newer = w.sameVersion(), release.Newer(d.Installed, d.Version)
		// A lone FW.BIN isn't an installation. A validated library with a
		// missing or damaged program can still be repaired on either path.
		p.canManage = d.Existing
	}
	if st == chooseAction {
		p.route = hubRoute
		return p
	}
	switch {
	case w.intent == intentOfficial:
		p.route = officialRoute
	case w.intent == intentRestoreStock || w.restoring:
		p.route = restoreStockRoute
	case w.intent == intentReactivate || w.reactivating:
		p.route = reactivateRoute
	case w.archive != "":
		p.route = removeRoute
	case w.intent == intentInstallPersistent || w.persistent:
		p.route = installPersistentRoute
	case w.intent == intentInstallRAM:
		p.route = installRAMRoute
	case w.intent == intentManageCard || st == manageCard || w.cardAction != idle:
		switch {
		case p.canManage && d.Installed == "":
			p.route = repairRoute
		case d != nil && d.Update && !p.same && !p.newer && (st == complete || st == cardWritten || st == eject) && w.cardAction == idle:
			p.route = updateRoute
		default:
			p.route = manageRoute
		}
	default:
		p.route = installRAMRoute
	}
	return p
}

func (p wizardPage) steps(l lang, reader bool) (string, []string, int) {
	t := l.t
	source, finish := t("连接相机", "Connect"), t("完成", "Finish")
	if p.intent.allowsReader() {
		source = t("连接存储卡", "Connect")
	}
	if reader {
		source = t("选择存储卡", "Select card")
	}
	switch p.route {
	case hubRoute:
		return t("安装与管理", "Install & Manage"), nil, 0
	case officialRoute:
		idx := 0
		switch p.step {
		case prepareResources:
			idx = 1
		case connect, officialReview, eject:
			idx = 2
		case cameraUpdate:
			idx = 3
		case cleanupCard:
			idx = 4
		case complete:
			idx = 5
		}
		return t("升级原厂固件", "Update Panasonic firmware"),
			[]string{t("查看版本", "Version"), t("准备固件", "Firmware"), t("写入存储卡", "SD card"), t("机身升级", "Update"), t("清理文件", "Clean up"), finish}, idx
	case restoreStockRoute:
		if p.restoreStageKey {
			idx := 0
			switch p.step {
			case connect:
				idx = 1
			case prepareResources, eject:
				idx = 2
			case service, driver:
				idx = 3
			case cameraUpdate:
				idx = 4
			case cleanupCard:
				idx = 5
			case complete:
				idx = 6
			}
			return t("恢复原厂系统", "Restore stock firmware"),
				[]string{t("确认恢复", "Confirm"), source, t("准备固件", "Firmware"), t("准备机身", "Prepare"), t("机身恢复", "Restore"), t("清理卡文件", "Clean up"), finish}, idx
		}
		idx := 0
		switch p.step {
		case connect:
			idx = 1
		case prepareResources, eject:
			idx = 2
		case cameraUpdate:
			idx = 3
		case cleanupCard:
			idx = 4
		case complete:
			idx = 5
		}
		return t("恢复原厂系统", "Restore stock firmware"),
			[]string{t("确认恢复", "Confirm"), source, t("准备固件", "Firmware"), t("机身恢复", "Restore"), t("清理卡文件", "Clean up"), finish}, idx
	case installPersistentRoute:
		idx := 0
		switch p.step {
		case review:
			idx = 1
		case prepareResources, eject:
			idx = 2
		case shortcut:
			idx = 3
		case service, driver:
			idx = 4
		case cameraUpdate:
			idx = 5
		case complete:
			idx = 6
		}
		return t("安装 Prismanta（持久化）", "Install Prismanta (Persistent)"),
			[]string{source, t("选择配置", "Configure"), t("准备固件", "Firmware"), t("设置按键", "Fn4 key"), t("准备机身", "Prepare"), t("机身安装", "Install"), finish}, idx
	case installRAMRoute:
		idx := 0
		switch p.step {
		case review, eject:
			idx = 1
		case shortcut:
			idx = 2
		case service, driver:
			idx = 3
		case complete:
			idx = 4
		}
		return t("试用 Prismanta（RAM）", "Try Prismanta (RAM)"),
			[]string{source, t("选择配置", "Configure"), t("设置按键", "Fn4 key"), t("临时激活", "Activate"), finish}, idx
	case reactivateRoute:
		if p.step == eject {
			return t("重新激活（RAM）", "Reactivate (RAM)"), []string{t("安全弹出", "Eject"), t("进入工程模式", "Service mode"), finish}, 0
		}
		return t("重新激活（RAM）", "Reactivate (RAM)"), []string{t("进入工程模式", "Service mode"), finish}, option(p.step == complete)
	}

	title := t("更新与管理存储卡", "Update & manage SD card")
	switch p.route {
	case updateRoute:
		title = t("更新存储卡固件", "Update card firmware")
	case repairRoute:
		title = t("修复存储卡固件", "Repair card firmware")
	case removeRoute:
		title = t("移除存储卡固件", "Remove card firmware")
	}
	steps := []string{source, t("管理存储卡", "Manage card")}
	if !reader {
		steps = append(steps, t("安全弹出", "Eject"))
	}
	steps = append(steps, finish)
	idx := 1
	switch p.step {
	case connect:
		idx = 0
	case cardWritten, eject:
		idx = 2
	case complete:
		idx = len(steps) - 1
	}
	return title, steps, idx
}

func (w *installation) restartRequired(page wizardPage) bool {
	return page.route == removeRoute || w.cardAction != idle || w.configuration.Peek() == 1 ||
		page.disabled || page.route == repairRoute || w.plan != nil && w.plan.NeedsRecovery()
}
