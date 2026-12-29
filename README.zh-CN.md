<p align="right"><a href="README.md">English</a> · <strong>简体中文</strong></p>

<div align="center">

<h1 align="center">
  <img src="docs/assets/Prismanta-symbol.svg" width="96" alt="" /><br />
  Prismanta
</h1>

适用于 Panasonic LUMIX G100D 的第三方固件，支持胶片模拟和自定义 LUT。

<p>
  <img src="docs/assets/badges/status-beta.svg" alt="Beta 测试版" />
  <img src="docs/assets/badges/target-g100d.svg" alt="LUMIX G100D" />
  <img src="docs/assets/badges/firmware-c11.svg" alt="固件 · C11 + ARM Thumb-2" />
  <img src="docs/assets/badges/studio-mygo.svg" alt="Studio · Go + MyGo" />
  <img src="docs/assets/badges/license-mit.svg" alt="Prismanta 自有代码采用 MIT 许可" />
</p>

**[下载](https://github.com/ZiyuZ/Prismanta/releases)**

</div>

<p align="center">
  <img src="docs/assets/g100d-zh.gif" alt="G100D 模拟器切换彩色和黑白胶片，再根据 Ontario 和 Everything Golden 两款 LUT 自动切换照片格调" width="720" /><br />
  <em>在模拟器中切换胶片和快捷 LUT。实机显示和成像效果可能有所不同。</em>
</p>

> [!NOTE]
> Prismanta 仍在开发中，目前仅支持临时激活。如果开机后未加载 Prismanta，请保留装有 Prismanta 的存储卡，在 Studio 的「安装向导」中选择「重新激活」。此操作只恢复 RAM 中的启动钩子，会保留卡上的固件和设置。

## 首次安装

> [!WARNING]
> Prismanta 仅支持原厂固件为 **V1.5 / MC3231** 的 Panasonic LUMIX **DC-G100D**。
>
> 使用第三方固件可能导致相机运行异常或 SD 卡数据丢失。安装或更新前，请备份 SD 卡并确保电量充足。写入和激活期间，请勿关机或断开 USB 连接。

安装需要一台 Windows x64 电脑和一根 USB 数据线。首次安装需要按组合键进入工程模式，激活完成后再正常开机。

1. 从 [Releases](https://github.com/ZiyuZ/Prismanta/releases) 下载 **Prismanta Studio** 的 Windows x64 ZIP。安装包已包含 Prismanta 固件。完整解压到可写目录，运行 `prismanta-studio.exe`，选择「安装 Prismanta」。
2. 使用 USB 数据线连接相机和电脑，在相机上选择 **PC (Storage)**。确认机型和版本。使用新卡时，可选择要安装的胶片和 LUT。选择「写入固件和资源」。等待 Studio 提示存储卡已安全弹出，USB 线可保持连接。
3. 在拍摄界面按下 **Fn4**。若屏幕左下角显示 **AEL**，表示设置正确。若未显示 AEL，请长按 Fn4 约 2 秒，选择 **AF/AE LOCK**。若长按后未显示设置菜单，请进入「自定义」→「操作」→「Fn按钮设置」→「用拍摄模式设置」，将 Fn4 设为 **AF/AE LOCK**。
4. 选择「已确认，开始激活」。关闭相机，保留电池，按住 **Fn4 + WB + DISP** 开机，随后松开按键。工程模式下仍可能显示拍摄画面。Studio 将自动检测并激活。若出现「安装驱动」，请阅读[驱动说明](https://github.com/ZiyuZ/Prismanta/blob/main/docs/winusb.zh-CN.md)并按 Windows 提示授权。
5. 激活完成后，拔下 USB 线，**关机后再开机**。屏幕显示「Prismanta 已加载」后，短按 **Fn4** 打开菜单。

<p align="center">
  <img src="docs/assets/g100d-buttons.png" alt="G100D 背面，Fn4 位于左上方，WB 和 DISP 位于右下方" width="404" /><br />
  <em>按住 Fn4 + WB + DISP 开机，进入工程模式。</em>
</p>

若激活中断，请按向导提示重新进入工程模式。Studio 会读取相机中的实际进度，再继续写入。

## 机身操作

可在机身 Prismanta「设置」或 Studio「偏好」中修改菜单快捷键。更新固件时默认保留机身的快捷键设置。

- 选择「胶片模拟」或「LUT」，按 **MENU/SET** 进入。使用前拨轮或上下键切换分类，使用后拨轮或左右键选择效果。
- 按 **Fn1** 微调当前效果。支持多种扫描版本的胶片可在「版本」中切换。按 **MENU/SET** 或半按快门应用并退出，按返回键撤销当前操作。
- 胶片和 LUT 每次只启用一种。选择「无胶片模拟」或「无 LUT」即可关闭对应效果。
- 在「设置」中，默认用**前拨轮切换分类**，用**后拨轮在当前分类内选择设置**。上下键可跨分类逐项浏览。用左右键、触屏或按住 **MENU/SET** 转动后拨轮调整参数。松开组合键后可继续调整，单按 **MENU/SET** 确认，按返回键撤销。按 **DISP** 查看说明和固件版本。

## 通过 Studio 管理相机

用 USB 连接相机并选择 **PC (Storage)**。如果机身设置与上次同步时不同，标题栏的同步图标会亮起。点击图标查看差异，选择「采用相机设置」可将机身上的修改带回 Studio。要把 Studio 中的胶片、快捷 LUT 和偏好同步到机身，请选择「写入相机」。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/studio-zh-dark.png" />
    <img src="docs/assets/studio-zh-light.png" alt="Studio 主页，显示原图与胶片效果的对比滑块、胶片模拟和快捷 LUT" width="900" />
  </picture>
</p>

### 浏览和整理 LUT

Studio 和机身按日常、人像、风景、夜景、电影感、创意和黑白整理 LUT。分类由 Prismanta 根据拍摄用途和效果编排，与输入照片格调相互独立。点击工具栏中的照片缩略图选择内置照片，或通过「打开照片」载入自己的照片，即可在同一张照片上对比不同 LUT。主页、胶片模拟和 LUT 库共用所选照片。

打开 LUT 可离线查看基础照片格调和中英文作者介绍。在选图菜单中选择「作者样片」可下载并缓存原图和成片。「自动选图」优先使用已缓存的作者原图，没有时按 LUT 匹配内置照片。「发现」详情页可对比作者的原图和成片，「我的 LUT」在原图上实时预览调整效果。

默认仅显示能自动切换格调的 LUT。取消勾选可查看全部。在「我的 LUT」中，可为每款 LUT 单独选择「机身格调」，同步后生效。标有「近似」的 LUT 会使用相近的格调，标有「待指定」的 LUT 默认保持机身当前格调。

V-Log L 和自定义格调需在机身选择。V-Log L 的最低 ISO 为 400。若未启用 V-Log L，固件会为需要 V-Log 输入的 LUT 做近似转换。

点击 **＋** 添加到「我的 LUT」，也可以在该页导入 `.cube` 或包含它们的 ZIP 文件。勾选要同步到相机的 LUT，拖动调整顺序，点击图钉加入快捷列表。G100D 使用 9³ 色表，实际效果可能与作者样片不同。

想换回精选组合，请在「偏好 → 资源选择 → 同步到相机的 LUT」一行点击「精选」。其他 LUT 会保留在 Studio 中，已有调整也会保留。

「偏好 → 恢复默认资源与偏好」会重置 Studio 中的胶片、LUT 和机身偏好，移除额外添加和导入的条目。原始文件保留，相机仅在同步后更新。

要从首次启动重新开始，在「偏好」中选择「清空本地配置」。确认后，Studio 会清空导入记录、同步记录和所有偏好，丢弃未同步的更改并返回欢迎页。若旧配置导致程序无法打开，可运行 `prismanta-studio.exe --reset`。仅想临时使用默认配置时，运行 `prismanta-studio.exe --fresh`。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/discover-zh-dark.webp" />
    <img src="docs/assets/discover-zh-light.webp" alt="「发现」页用海岸、日落、人像等场景预览不同 LUT" width="900" />
  </picture>
</p>

## 更新

Studio 默认在启动时检查固件和应用更新，也可在「偏好」中选择「检查更新」。

- **Prismanta 固件**　连接相机并选择 **PC (Storage)**，在更新提示中选择新版 **Prismanta**。向导默认保留现有配置，选择「写入固件」即可。安全弹出后断开 USB，打开机身上的 Prismanta 菜单。若已关闭更新检查，请在机身 Prismanta 设置中选择「重载固件」。
- **Studio**　保存或同步修改，再选择新版 **Studio**。更新完成后，Studio 会自动重启。

更新或重装同一版本时，可选择「恢复最新默认配置」，再点击「写入固件并恢复默认配置」。相机和 Studio 将恢复当前 Studio 内置的精选胶片、LUT 和默认机身偏好，菜单语言跟随 Studio，快捷键恢复为短按 Fn4。额外添加的 LUT 和未同步的调整会从 Studio 中移除，照片和源文件不变。

## 卸载

如需移除卡上的固件，请先连接相机并选择 **PC (Storage)**。在 Studio「安装向导」的确认页选择「移除固件…」并确认。Studio 会删除当前固件，将 `PRISM` 中的其余内容保存在卡上的 `PRISM-backup-日期-时间` 文件夹中。照片和本机设置不变。下次安装时可重新选择资源。

如只需解除临时激活，可跳过上一步。安全弹出后拔下 USB 线并关闭相机，待指示灯熄灭后，**取出电池再装回**。

## 致谢

感谢 [LUMIX Lab](https://www.panasonic.com/global/consumer/lumix/lumix-lab.html) 社区的创作者。LUT 和样片的作者见 Studio 中的作品详情。

Prismanta 自有代码采用 [MIT 许可](LICENSE)。部分胶片数据来自 t3mujinpack 和 NOVA。感谢 ColorReps 提供 [GR 正片](https://colorreps.com/lut/ricoh-gr-positive-film)和 [GR 负片](https://colorreps.com/lut/ricoh-gr-negative-film)的 LUT，Prismanta 已将其转换为 G100D 使用的色表。GR 高反差黑白采用 Prismanta 独立设计的黑白曲线。NOVA 的相关代码和资源适用 [MIT 与 Commons Clause 附加条款](third_party/nova/LICENSE)。字体使用 Noto Sans SC 和 Barlow Condensed，参考照片来自 Unsplash 和 [Wikimedia Commons](https://github.com/ZiyuZ/Prismanta/blob/main/studio/assets/samples/CREDITS.md)。

特别感谢 [frxncyyy/nova](https://github.com/frxncyyy/nova) 和 [SodaPromise/nova-on-g100d](https://github.com/SodaPromise/nova-on-g100d) 两个项目的贡献者，前者开发了 NOVA 固件，后者将它移植到了 LUMIX G100D。
