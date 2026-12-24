<div align="center">

# Prismanta · LUMIX G100D 胶片模拟与 LUT 固件

Prismanta 为 Panasonic LUMIX G100D 提供 21 款胶片模拟，支持导入自定义 LUT。

[English](README.md) · **简体中文** · [下载与版本说明](https://github.com/ZiyuZ/Prismanta/releases)

<img src="docs/assets/g100d-zh.jpg" alt="G100D 模拟器中的胶片分类和选择菜单，当前选中 Classic Neg" width="720" />

*模拟器画面，实机显示和成像效果可能有所不同。*

</div>

> **Alpha 测试版**　仅支持 Panasonic LUMIX **DC-G100D**，原厂固件 **V1.5 / MC3231**。安装需要 Windows x64 电脑、USB 数据线和机内 SD 卡，无需读卡器。

## 在相机上选色

默认短按 **Fn4** 打开 Prismanta。主菜单有「胶片模拟」「LUT」和「设置」三个入口。转动拨轮选择，按 **MENU/SET** 进入。

例如，进入「胶片模拟」后，用前拨轮选「负片」，用后拨轮选 Portra 400，半按快门即可应用并回到拍摄画面。**关机前再次按快捷键，会直接回到刚才的分类和胶片。** 要切换到 LUT，按返回键回到主菜单。

| 操作 | 选色 | 微调 |
| --- | --- | --- |
| 前拨轮或上下键 | 切换分类 | 选择参数 |
| 后拨轮或左右键 | 预览效果 | 调整数值 |
| Fn1 | 微调当前效果 | — |
| Fn2 / Fn3 | 上一页 / 下一页 | — |
| DISP | 隐藏或显示菜单 | 隐藏或显示菜单 |
| MENU/SET 或半按快门 | 应用并退出 | 应用并退出 |
| 返回键（删除键） | 撤销预览，回到主菜单 | 撤销本次微调，回到选色页 |

- **胶片和 LUT** 每次只启用一种效果。要恢复原色，在当前效果所属的页面选「无胶片模拟」或「无 LUT」。
- **快捷列表** 可直接选用任意分类中的 LUT。要把常用的 LUT 放到「快捷」分类，长按 MENU/SET，再短按保存。用同样的操作可将它移出快捷列表。
- **微调** 每款胶片和 LUT 分别保存强度、色温、色调和对比度。在微调页按回放键可重置参数。
- **设置** 可将快捷键设为 Fn1 至 Fn4、MENU/SET 或 DISP，选择短按或长按。也可以设置是否在开机时恢复上次使用的效果，以及是否允许半按快门退出菜单。

## 首次安装

Prismanta 是第三方固件。请先备份 SD 卡，确保相机电量充足。写入和激活期间保持 USB 连接，等向导提示后再拔线。

1. 从 [Releases](https://github.com/ZiyuZ/Prismanta/releases) 下载 **Prismanta Studio** 的 Windows x64 ZIP。安装包已包含 G100D 固件。完整解压到可写目录，运行 `prismanta-studio.exe`，选择「安装 Prismanta 固件」。
2. 用 USB 数据线连接相机，在机身上选择 **PC (Storage)**。确认机型和版本后，点「写入固件和资源」。等 Studio 提示磁盘已安全弹出，再拔下 USB 线。
3. 在拍摄模式下确认 **Fn4** 已设为 **AF/AE LOCK**。如果已显示 **AFL/AEL**，可直接继续。若长按 Fn4 没有打开设置，进入「自定义」→「操作」→「Fn按钮设置」→「用拍摄模式设置」手动修改。
4. 关机，按住 **Fn4 + WB + DISP** 开机。开机后松开按键，重新连接 USB。工程模式可能仍显示正常拍摄画面，等 Studio 检测到相机后点「完成安装」。
5. 向导提示安装完成后，拔线，正常关机再开机。看到「Prismanta 已加载」后，按设置的快捷键打开菜单。

## 用 Studio 管理相机

通过 USB 连接相机，选择 **PC (Storage)**。Studio 会读取机内配置。可以拖动调整胶片顺序、导入 `.cube` 文件、整理快捷 LUT 或修改机身偏好。

有待应用的修改时，标题栏会显示「**应用到相机**」。点击后在当前页面确认写入。如果机内配置也有变化，Studio 会提示冲突。选择「放弃修改并读取相机」会丢弃尚未应用的本地修改。

## 更新固件

**新固件在相机下次开机时生效。** Studio 将新版写入机内 SD 卡，当前运行的固件会一直保留到关机。

1. 连接相机并选择 **PC (Storage)**，点 Studio 标题栏的「更新固件」，确认「更新固件和资源」。
2. 等相机磁盘安全弹出后拔线，关闭相机再开机。正常更新无需按组合键、重新激活或取出电池。
3. 打开机身上的 Prismanta「设置」，查看顶部的运行版本。如果重启后没有加载，可在向导中选择「重启后未加载？重新激活」。

Studio 显示的「机内 SD 卡」版本指卡上的文件。「最近一次启动」来自相机留下的启动记录，下次连接时可在「偏好」中查看。

Studio 与固件独立发布。Studio 启动时会检查两者的更新，也可以在「偏好」中手动检查。更新 Studio 前请先应用待保存的修改，再点「更新并重启」。

## 致谢

Prismanta 自有代码采用 MIT 许可。胶片数据来自 t3mujinpack 和 NOVA。NOVA 的相关代码和资源适用 [MIT 与 Commons Clause 附加条款](third_party/nova/LICENSE)。字体使用 Noto Sans SC 和 Barlow Condensed，参考样片来自 Unsplash。

特别感谢 [frxncyyy/nova](https://github.com/frxncyyy/nova) 和 [SodaPromise/nova-on-g100d](https://github.com/SodaPromise/nova-on-g100d) 两个项目的贡献者，前者开发了 NOVA 固件，后者将它移植到了 LUMIX G100D。
