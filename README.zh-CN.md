<p align="right"><a href="README.md">English</a> · <strong>简体中文</strong></p>

<div align="center">

<h1 align="center">
  <img src="docs/assets/Prismanta-symbol.svg" width="96" alt="" /><br />
  Prismanta
</h1>

Prismanta 是适用于 Panasonic LUMIX G100D 的第三方固件。用相机选择拍摄效果，用 Windows 版 Studio 安装固件、整理胶片和 LUT。

<p>
  <img src="docs/assets/badges/target-g100d.svg" alt="LUMIX G100D" />
  <img src="docs/assets/badges/firmware-c11.svg" alt="固件 · C11 + ARM Thumb-2" />
  <img src="docs/assets/badges/studio-mygo.svg" alt="Studio · Go + MyGo" />
  <img src="docs/assets/badges/license-mit.svg" alt="Prismanta 自有代码采用 MIT 许可" />
</p>

**[下载 Studio · Windows x64](https://github.com/ZiyuZ/Prismanta/releases/latest)** · [首次安装](#首次安装) · [使用指南](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.zh-CN.md) · [更新记录](https://github.com/ZiyuZ/Prismanta/releases)

</div>

<p align="center">
  <img src="docs/assets/g100d-zh.gif" alt="在 G100D 模拟器中预览收藏的胶片，按住 Fn3 对比 Acros 100 的效果，再切换 Daydream 和 Everything Golden" width="720" /><br />
  <em>模拟器演示。选择 Daydream 时切换到 V-Log L，选择 Everything Golden 时切回标准。实机效果可能有所不同。</em>
</p>

## 主要功能

- **胶片模拟**　取景时切换胶片、比较扫描版本，调整强度和色调。
- **LUT**　浏览 LUMIX Lab 榜单或导入自己的 LUT。机身可根据 LUT 自动切换照片格调。
- **照片直出**　按取景框直接裁切 JPEG。支持颗粒、黑柔、光晕和日期印记。
- **相机管理**　在 Studio 里预览效果、整理收藏的胶片和 LUT、同步机身设置和更新存储卡。

## 首次安装

> [!WARNING]
> 仅支持原厂固件为 **V1.5 / MC3231** 的 Panasonic LUMIX **DC-G100D**。第三方固件可能导致相机异常或数据丢失。请先备份存储卡并充满电。写卡和工程模式通信期间请保持 USB 连接。**机身升级或恢复期间切勿关机、取出电池或存储卡。**

从 [Releases](https://github.com/ZiyuZ/Prismanta/releases) 下载 **Prismanta Studio** Windows x64 ZIP，将 `prismanta-studio.exe` 解压到可写目录后运行。程序已内嵌 G100D 适用的 Prismanta 固件，第三方许可可在「偏好」的「关于」中查看。在欢迎页选择「安装与管理」，或从 Studio 标题栏打开「安装向导」。

- **第一次用 Prismanta，建议先选「试用（RAM）」。** 可以先体验胶片模拟和 LUT，不改写机身系统。取出电池或相机进入深度休眠后，需要重新激活。长时间不开机时，即使电池还在，相机也可能进入深度休眠。卡上的固件和设置会保留。
- **安装（持久化）** 会在机身安装加载器。断电后仍能加载。开机时请插入装有 Prismanta 的存储卡。也可以先试用，之后再回来安装。

两种安装都需要 **USB 数据线**。读卡器可以管理已安装的存储卡，也可以[准备松下原厂升级包](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.zh-CN.md#stock)。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/wizard-zh-dark.png" />
    <img src="docs/assets/wizard-zh-light.png" alt="安装与管理向导，提供 RAM 试用、持久化安装、存储卡管理、重新激活和恢复原厂" width="800" />
  </picture>
</p>

[连接相机、进入工程模式和完成安装](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.zh-CN.md#install)

进入拍摄界面后，默认短按 **Fn4** 打开 Prismanta 菜单。若工程模式通信中断，请按向导提示重新进入工程模式。

## 机身操作

可在机身 Prismanta「设置」或 Studio「偏好」中修改菜单快捷键。更新固件时默认保留机身的快捷键设置。

- **前拨轮切换顶部分类，黄框留在当前行。** 上下键移动黄框，左右键或后拨轮调整框内的选项。只有一行可调时，两个拨轮都控制这一行。也可以直接点按屏幕。
- 「设置 → 操作 → 菜单入口」默认为「上次位置」。重新打开菜单时会回到上次的页面和黄框位置。关机或重新加载固件后，从主菜单开始。
- 选择「胶片模拟」或「LUT」，按 **MENU/SET** 进入。按上切换到分类，按下回到列表。
- 选中胶片或 LUT 后，长按 **MENU/SET** 收藏或取消收藏，短按确认。收藏的项目带有黄色书签，可在对应列表最前面的「收藏」分类中找到。
- 菜单中按住 **Fn3** 暂时关闭胶片或 LUT 效果，松开恢复。机身格调保持不变。模拟器中按住数字键 **3**。
- 按 **Fn1** 微调当前效果。支持多种扫描版本的胶片可在「版本」中切换。按 **MENU/SET** 或半按快门应用并退出，按返回键撤销当前操作。
- 胶片和 LUT 每次只启用一种。选择「无胶片模拟」或「无 LUT」即可关闭对应效果。
- 首次进入「设置」时选中中间一行。按上选分类，按下改数值。按 **MENU/SET** 进入下一行，在数值行按 **MENU/SET** 应用并退出。按返回键撤销。按 **DISP** 展开或收起当前选项的说明。选中「系统 → 重新加载固件」可查看版本号。

在「画面 → 画幅」选择比例，JPEG 会按取景框裁切。选「原比例」可保留完整画面。按 **Fn1** 隐藏菜单取景，按 **MENU/SET** 确认。日期印在框内。拍摄 RAW+JPEG 可同时保留完整 RAW。

[查看取景框和日期印记示例](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.zh-CN.md#picture)

## 通过 Studio 管理相机

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/studio-zh-dark.png" />
    <img src="docs/assets/studio-zh-light.png" alt="Studio 主页，显示原图与胶片效果的对比滑块、胶片模拟和收藏的 LUT" width="900" />
  </picture>
</p>

- **胶片模拟**　按名称、品牌或缩写搜索。例如输入 `NC` 或 `CN` 就能找到 Classic Neg。
- **查找 LUT**　在「发现」浏览 LUMIX Lab 的综合、照片和视频周榜或月榜。「LUMIX Lab」可按分类筛选，「风格模拟」支持按厂商筛选和离线预览。点击工具栏的照片缩略图，用同一张照片比较不同效果。
- **整理 LUT**　点击 **＋** 添加到「我的 LUT」，也可以在该页导入 `.cube` 或包含它们的 ZIP 文件。勾选要同步到相机的 LUT，拖动调整顺序，点击书签图标收藏。G100D 使用 9³ 色表，实际效果可能与作者样片不同。

用 USB 连接相机并选择 **PC (Storage)**。再次连接同一张卡时，如果只有机身设置变化，Studio 会自动读入。两边都有改动时，标题栏的同步图标会亮起。点击图标查看差异，选择「采用相机设置」可将机身上的修改带回 Studio。要把 Studio 中的胶片、LUT、收藏和偏好同步到机身，请选择「写入相机」。

存储卡上的资源库最多容纳 1,024 项，每个胶片扫描版本和每款 LUT 各占一项。

[LUMIX Lab 榜单、作者样片和自动切换格调](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.zh-CN.md#lut) · [选择精选 LUT、恢复默认值或重置 Studio](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.zh-CN.md#library)

## 更新与管理存储卡

Studio 默认在启动时检查更新，也可以在「偏好」中选择「检查更新」。完整更新包包含 Studio 和同版本的 Prismanta 固件，无需另下固件包。更新前请保存或同步修改，完成后 Studio 会自动重启。

**更新卡上固件**　更新 Studio 不会自动改写存储卡。连接相机后，在提示中选择「立即更新」，或打开「安装向导 → 更新与管理存储卡」。

1. 用 USB 连接相机并选择 **PC (Storage)**，或将已安装的卡插入读卡器，点击「使用读卡器」并选择卡的根目录。
2. 核对盘符及版本，点击「保留配置并更新」。重写同一版本时，点击「保留配置并重写」。需要停用、重新启用、回退至备份或清理更新包时，打开下方的「更多操作」。
3. 相机直连时，写入后可选「继续调整」返回 Studio，或选「安全弹出」。调整完点击标题栏同步按钮旁的弹出图标，可选「同步并弹出」或「直接弹出」。按提示拔线后，回到取景画面后稍等片刻。若未自动加载，打开 Prismanta 菜单，选择「设置 → 系统 → 重新加载固件」。使用读卡器时，先安全弹出存储卡，关机装卡后再开机。

在机身「设置 → 系统 → 加载新固件」中，可选择「回到取景时」（默认）或「打开菜单时」自动加载，也可选「仅提示」或「关」。更新时保留已有设置。

[下载线路与校验](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.zh-CN.md#downloads) · [清除配置并恢复默认资源](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.zh-CN.md#reset)

## 卸载

**只用过「试用（RAM）」？无需恢复原厂系统。** 安全弹出后拔线，关机并等待指示灯熄灭，再取出电池即可结束试用。卡上的文件会保留。

**仅移除卡上文件**　在「更新与管理存储卡」打开「更多操作 → 移除固件…」。Studio 会删除主程序并把其余资源与设置归档到卡上的 `PRISM-backup-日期-时间` 文件夹。此操作不会移除机身中的持久化加载器。

**移除持久化加载器**　请在「安装向导」选择「恢复原厂系统（卸载）」。充满电，插入经相机格式化的存储卡，通过 USB 连接相机并选择 **PC (Storage)**。Studio 会准备恢复文件，并将卡上已有的 Prismanta 资源和设置归档。

按向导提示拔线，**关机再开机**，按回放键 ▶，选「是」并按 **MENU/SET**。等待自动重启后，保留同一张卡并重新连接 **PC (Storage)**，选择「清理恢复文件」。Studio 会核对存储卡和恢复文件，保留照片和归档。若选择「稍后清理」，请在恢复完成后删除卡根目录的 `G100DV15.bin`，避免再次出现升级提示。

## 致谢

感谢 [LUMIX Lab](https://www.panasonic.com/global/consumer/lumix/lumix-lab.html) 社区的创作者。LUT 和样片的作者见 Studio 中的作品详情。

感谢 João Almeida 和 [t3mujinpack](https://github.com/t3mujinpack/t3mujinpack) 贡献者以 [MIT 许可](third_party/t3mujinpack/LICENSE) 开放胶片模拟色表。Prismanta 将其中的 Fortia SP 50、ColorPlus 200 和 Ektachrome 100 G 等色表转换为 G100D 使用的格式。部分胶片数据也来自 NOVA。

**GR 系列**　感谢 [bastibe 提供的 GR III 色卡照片](https://github.com/bastibe/Darktable-Film-Simulation-Panel/tree/d6effd55cf37ce208c24cf8d072ac14028ca289b/styles_source)。Prismanta 对比同一次曝光的标准和正片模式，拟合出 GR Positive 色表。GR Negative 使用 [ColorReps 的负片 LUT](https://colorreps.com/lut/ricoh-gr-negative-film)，GR 高反差黑白使用 Prismanta 自行设计的曲线。三款均为第三方模拟。

Prismanta 自有代码采用 [MIT 许可](LICENSE)。NOVA 的相关代码和资源适用 [MIT 与 Commons Clause 附加条款](third_party/nova/LICENSE)。字体使用 Noto Sans SC 和 Barlow Condensed，参考照片来自 Unsplash 和 [Wikimedia Commons](https://github.com/ZiyuZ/Prismanta/blob/main/studio/assets/samples/CREDITS.md)。

特别感谢 [frxncyyy/nova](https://github.com/frxncyyy/nova) 和 [SodaPromise/nova-on-g100d](https://github.com/SodaPromise/nova-on-g100d) 两个项目的贡献者，前者开发了 NOVA 固件，后者将它移植到了 LUMIX G100D。
