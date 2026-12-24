<div align="center">

# Prismanta · LUMIX G100D 胶片模拟与 LUT 固件

Prismanta 是 Panasonic LUMIX G100D 的第三方固件，提供 21 款胶片模拟，支持导入自定义 LUT。

<p>
  <img src="docs/assets/badges/status-wip.svg" alt="开发中" />
  <img src="docs/assets/badges/target-g100d.svg" alt="LUMIX G100D" />
  <img src="docs/assets/badges/firmware-c11.svg" alt="固件 · C11 + ARM Thumb-2" />
  <img src="docs/assets/badges/studio-gpui.svg" alt="Studio · Rust + GPUI Kit 1.1" />
  <img src="docs/assets/badges/license-mit.svg" alt="Prismanta 自有代码采用 MIT 许可" />
</p>

[English](README.md) · **简体中文** · [下载与版本说明](https://github.com/ZiyuZ/Prismanta/releases)

</div>

<p align="center">
  <img src="docs/assets/g100d-zh.jpg" alt="模拟器中的 G100D 胶片选择菜单，当前选中 Classic Neg" width="720" /><br />
  <em>模拟器画面，实机显示和成像效果可能有所不同。</em>
</p>

## 首次安装

> **Alpha 测试版**　仅支持 Panasonic LUMIX **DC-G100D**，原厂固件 **V1.5 / MC3231**。

准备一台 Windows x64 电脑和一根 USB 数据线。SD 卡全程留在相机里，无需读卡器。安装前请备份 SD 卡，确保相机电量充足。写入和激活期间请保持连接。

1. 从 [Releases](https://github.com/ZiyuZ/Prismanta/releases) 下载 **Prismanta Studio** 的 Windows x64 ZIP。安装包已包含 G100D 固件。完整解压到可写目录，运行 `prismanta-studio.exe`，选择「安装 Prismanta 固件」。
2. 用 USB 数据线连接相机，在机身上选择 **PC (Storage)**。确认机型和版本后，点「写入固件和资源」。等 Studio 提示磁盘已安全弹出，再拔下 USB 线。
3. 在拍摄界面按下 **Fn4**。如果屏幕左下角出现 **AEL**，可直接继续。否则长按 Fn4 约 2 秒，选择 **AF/AE LOCK**。若长按未打开设置，进入「自定义」→「操作」→「Fn按钮设置」→「用拍摄模式设置」手动修改。
4. 关机，按住 **Fn4 + WB + DISP** 开机。开机后松开按键，重新连接 USB。工程模式可能仍显示正常拍摄画面，等 Studio 检测到相机后点「完成安装」。
5. 向导提示安装完成后，拔线，正常关机再开机。看到「Prismanta 已加载」后，按设置的快捷键打开菜单。

## 机身操作

默认短按 **Fn4** 打开菜单，选择「胶片模拟」或「LUT」，按 **MENU/SET** 进入。

- 用前拨轮或上下键切换分类，用后拨轮或左右键选择效果。
- 按 **Fn1** 微调当前效果。按 **MENU/SET** 或半按快门应用并退出，按返回键撤销当前操作。
- 胶片和 LUT 每次只启用一种。选择「无胶片模拟」或「无 LUT」即可关闭对应效果。

## 通过 Studio 管理相机

用 USB 连接相机并选择 **PC (Storage)**。在 Studio 中可以调整胶片顺序、导入 `.cube` 文件、整理快捷 LUT 和设置机身快捷键。修改后点标题栏的「**应用到相机**」，确认写入。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/studio-zh-dark.png" />
    <img src="docs/assets/studio-zh-light.png" alt="Prismanta Studio 设备主页，显示 G100D 固件版本、胶片顺序、快捷 LUT 预览和机身偏好" width="900" />
  </picture>
</p>

## 更新

Studio 启动时会分别检查固件和应用更新，也可以在「偏好」中手动检查。

- **相机固件**　连接相机并选择 **PC (Storage)**，点「更新固件」并确认写入。等磁盘安全弹出后拔线，**关机再开机，新固件才会生效**。正常更新无需重新激活。可在机身 Prismanta「设置」顶部查看运行版本。
- **Studio**　先将待应用的修改写入相机，再点「更新并重启」。

## 致谢

Prismanta 自有代码采用 MIT 许可。胶片数据来自 t3mujinpack 和 NOVA。NOVA 的相关代码和资源适用 [MIT 与 Commons Clause 附加条款](third_party/nova/LICENSE)。字体使用 Noto Sans SC 和 Barlow Condensed，参考样片来自 Unsplash。

特别感谢 [frxncyyy/nova](https://github.com/frxncyyy/nova) 和 [SodaPromise/nova-on-g100d](https://github.com/SodaPromise/nova-on-g100d) 两个项目的贡献者，前者开发了 NOVA 固件，后者将它移植到了 LUMIX G100D。
