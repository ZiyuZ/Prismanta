<p align="right"><a href="README.md">English</a> · <strong>简体中文</strong></p>

<div align="center">

# Prismanta

适用于 Panasonic LUMIX G100D 的第三方固件，内置 98 款胶片模拟，支持自定义 LUT。

<p>
  <img src="docs/assets/badges/status-alpha.svg" alt="Alpha 测试版" />
  <img src="docs/assets/badges/target-g100d.svg" alt="LUMIX G100D" />
  <img src="docs/assets/badges/firmware-c11.svg" alt="固件 · C11 + ARM Thumb-2" />
  <img src="docs/assets/badges/studio-gpui.svg" alt="Studio · Rust + GPUI Kit 1.1" />
  <img src="docs/assets/badges/license-mit.svg" alt="Prismanta 自有代码采用 MIT 许可" />
</p>

**[下载](https://github.com/ZiyuZ/Prismanta/releases)**

</div>

<p align="center">
  <img src="docs/assets/g100d-zh.jpg" alt="模拟器中的 G100D 胶片选择菜单，当前选中 Classic Neg" width="720" /><br />
  <em>模拟器画面，实机显示和成像效果可能有所不同。</em>
</p>

## 首次安装

> [!WARNING]
> Prismanta 仅支持原厂固件为 **V1.5 / MC3231** 的 Panasonic LUMIX **DC-G100D**。
>
> 使用第三方固件可能导致相机运行异常或 SD 卡数据丢失。安装或更新前，请备份 SD 卡并确保电量充足。写入和激活期间，请勿关机或断开 USB 连接。

安装需要一台 Windows x64 电脑和一根 USB 数据线。无需取出 SD 卡或使用读卡器。

1. 从 [Releases](https://github.com/ZiyuZ/Prismanta/releases) 下载 **Prismanta Studio** 的 Windows x64 ZIP。安装包已包含 G100D 固件。完整解压到可写目录，运行 `prismanta-studio.exe`，选择「安装 Prismanta 固件」。
2. 使用 USB 数据线连接相机和电脑，在相机上选择 **PC (Storage)**。确认机型和版本。新卡首次安装时可选择胶片和 LUT，默认包含 16 款胶片和 6 个 LUT。选择「写入固件和资源」。待 Studio 提示磁盘已安全弹出后，拔下 USB 线。
3. 在拍摄界面按下 **Fn4**。若屏幕左下角显示 **AEL**，请选择「下一步」。若未显示 AEL，请长按 Fn4 约 2 秒，选择 **AF/AE LOCK**。若长按后未显示设置菜单，请进入「自定义」→「操作」→「Fn按钮设置」→「用拍摄模式设置」，将 Fn4 设为 **AF/AE LOCK**。
4. 关闭相机，同时按住 **Fn4 + WB + DISP** 开机。开机后松开按键，重新连接 USB 线。工程模式下仍可能显示拍摄画面。待 Studio 检测到工程模式后，选择「完成安装」。
5. 安装完成后，拔下 USB 线，**关机后再开机**。屏幕显示「Prismanta 已加载」后，短按 **Fn4** 打开菜单。

## 机身操作

可在机身 Prismanta「设置」或 Studio「偏好」中修改菜单快捷键。更新固件时会保留机身的快捷键设置。

- 选择「胶片模拟」或「LUT」，按 **MENU/SET** 进入。使用前拨轮或上下键切换分类，使用后拨轮或左右键选择效果。
- 按 **Fn1** 微调当前效果。支持多种扫描版本的胶片可在「版本」中切换。按 **MENU/SET** 或半按快门应用并退出，按返回键撤销当前操作。
- 胶片和 LUT 每次只启用一种。选择「无胶片模拟」或「无 LUT」即可关闭对应效果。

## 通过 Studio 管理相机

用 USB 连接相机并选择 **PC (Storage)**。在 Studio 中可以调整胶片顺序、导入 `.cube` 文件、整理快捷 LUT 和设置机身快捷键。修改完成后，在标题栏选择「**应用到相机**」并确认写入。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/studio-zh-dark.png" />
    <img src="docs/assets/studio-zh-light.png" alt="Prismanta Studio 设备主页，显示 G100D 固件版本、胶片顺序、快捷 LUT 预览和机身偏好" width="900" />
  </picture>
</p>

## 更新

> [!IMPORTANT]
> **从 G100D 固件 0.1.7 或更早版本升级时，需要重新安装一次。** 请手动下载 [Studio Alpha 3 压缩包](https://github.com/ZiyuZ/Prismanta/releases/tag/studio-v0.1.0-alpha.3)，按向导完成全部安装步骤。相机改为从 `PRISM/FW.BIN` 加载固件，仅替换卡根目录的旧文件无法激活新版。请保留原有的 `PRISM` 文件夹，以保留资源库和机身设置。

Studio 启动时会分别检查固件和应用更新，也可以在「偏好」中手动检查。

- **相机固件**　连接相机并选择 **PC (Storage)**，选择「更新固件」并确认写入。待磁盘安全弹出后，拔下 USB 线并打开 Prismanta 菜单。从 0.1.8 起，可尝试通过「设置 → 重新加载固件」免重启更新。若「设置」顶部的版本号未变化，请保留电池，关机后再开机。
- **Studio**　请先将修改应用到相机，再选择「更新并重启」。

## 卸载

拔下 USB 线并关闭相机，待指示灯熄灭后，**取出电池再装回**即可卸载 Prismanta。下次开机将使用原厂固件。SD 卡上的文件和设置会保留，若要再次使用 Prismanta，请在 Studio 中重新激活。

## 致谢

Prismanta 自有代码采用 [MIT 许可](LICENSE)。部分胶片数据来自 t3mujinpack 和 NOVA。感谢 ColorReps 提供 [GR 正片](https://colorreps.com/lut/ricoh-gr-positive-film)和 [GR 负片](https://colorreps.com/lut/ricoh-gr-negative-film)的 LUT，Prismanta 已将其转换为 G100D 使用的色表。GR 高反差黑白采用 Prismanta 独立设计的黑白曲线。NOVA 的相关代码和资源适用 [MIT 与 Commons Clause 附加条款](third_party/nova/LICENSE)。字体使用 Noto Sans SC 和 Barlow Condensed，参考样片来自 Unsplash。

特别感谢 [frxncyyy/nova](https://github.com/frxncyyy/nova) 和 [SodaPromise/nova-on-g100d](https://github.com/SodaPromise/nova-on-g100d) 两个项目的贡献者，前者开发了 NOVA 固件，后者将它移植到了 LUMIX G100D。
