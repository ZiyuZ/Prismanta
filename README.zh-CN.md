<div align="center">

# Prismanta · LUMIX G100D 胶片模拟与 LUT 固件

Prismanta 为 LUMIX G100D 提供 21 款胶片模拟，支持导入自定义 LUT 并在机身上实时预览效果。

[English](README.md) · **简体中文** · [下载与版本说明](https://github.com/ZiyuZ/Prismanta/releases)

<img src="docs/assets/g100d-zh.jpg" alt="Prismanta 模拟器中的 G100D 胶片选择菜单" width="720" />

*模拟器画面 · 实机显示和成像效果可能有所不同*

</div>

## 在相机上选色

第一次按快捷键打开菜单，用拨轮选「胶片模拟」「LUT」或「设置」，按 MENU/SET 进入。确认效果并退出后，再按快捷键会回到上次的选色页面。按返回键可回到主菜单。

| 操作 | 选色 | 微调 |
| --- | --- | --- |
| 前拨轮或上下键 | 切换分类 | 选择参数 |
| 后拨轮或左右键 | 预览效果 | 调整数值 |
| Fn1 | 微调当前效果 | — |
| Fn2 / Fn3 | 上一页 / 下一页 | — |
| DISP | 暂时隐藏菜单 | 暂时隐藏菜单 |
| MENU/SET 或半按快门 | 应用并退出 | 应用并退出 |
| 返回键 | 撤销预览，回到主菜单 | 撤销微调，回到选色页 |

可在「设置」中关闭半按快门退出。选择「无胶片模拟」或「无 LUT」即可关闭对应效果。浏览 LUT 时，直接选用任意分类中的 LUT 即可。长按 MENU/SET 可将它加入或移出快捷列表，再按 MENU/SET 保存。

- **胶片模拟**　从 Classic Neg、Portra 400 到 Acros 100，全部 21 款都能直接选。常用的可以排到最前面。
- **自定义 LUT**　导入自己的 `.cube` 文件，保存到机内 SD 卡。胶片与 LUT 一次启用一种。
- **微调**　调节强度、色温、色调和对比度。各款胶片和 LUT 分别保留自己的参数。

## 第一次安装

> **Alpha 测试阶段。** 仅适用于 Panasonic LUMIX **DC-G100D**，原厂固件 **V1.5 / MC3231**。这是第三方增强固件。请先备份 SD 卡，确保电量充足，写入期间保持连接。

1. 从 [Releases](https://github.com/ZiyuZ/Prismanta/releases) 选择 **Prismanta Studio** 的 Windows x64 压缩包。首次安装只需这一个包，里面已带 G100D 固件。若尚无安装包，请等待首个测试版。
2. 将整个 ZIP 解压到可写目录，运行 `prismanta-studio.exe`，选择「安装固件」。
3. 用 USB 数据线连接相机，选择 **PC (Storage)**。在向导中核对版本，确认写入，再按提示完成首次激活。SD 卡可以一直留在相机里。

Studio 也可以用来预览效果、调整胶片顺序、管理 LUT 和设置机身快捷键。通过 USB 连接相机后，点标题栏的「应用到相机」，在当前页面确认写入。

## 更新

Studio 和 G100D 固件独立发布。Studio 启动时会检查两者的更新，也可以在「偏好」中手动检查。

- **相机固件**　新版先下载到电脑。连接相机后，点标题栏的「更新固件」，确认写入，安全弹出后重启相机。SD 卡上的版本表示已写入的文件，重启后可在机身 Prismanta 设置页确认运行版本。
- **Studio**　点「更新并重启」完成替换。更新前请先同步尚未保存的修改。

## 致谢

Prismanta 自有代码采用 MIT 许可。胶片数据来自 t3mujinpack 和 [NOVA](https://github.com/frxncyyy/nova)。NOVA 的相关代码和资源适用 [MIT 与 Commons Clause 附加条款](https://github.com/ZiyuZ/Prismanta/blob/main/third_party/nova/LICENSE)。字体使用 Noto Sans SC 和 Barlow Condensed，参考样片来自 Unsplash。
