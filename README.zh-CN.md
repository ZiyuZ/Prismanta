<p align="right"><a href="README.md">English</a> · <strong>简体中文</strong></p>

<div align="center">

<h1 align="center">
  <img src="docs/assets/Prismanta-symbol.svg" width="96" alt="" /><br />
  Prismanta
</h1>

适用于 Panasonic LUMIX G100D 的第三方固件，支持胶片模拟和自定义 LUT。

<p>
  <img src="docs/assets/badges/version.svg" alt="版本 0.5.1" />
  <img src="docs/assets/badges/target-g100d.svg" alt="LUMIX G100D" />
  <img src="docs/assets/badges/firmware-c11.svg" alt="固件 · C11 + ARM Thumb-2" />
  <img src="docs/assets/badges/studio-mygo.svg" alt="Studio · Go + MyGo" />
  <img src="docs/assets/badges/license-mit.svg" alt="Prismanta 自有代码采用 MIT 许可" />
</p>

**[下载](https://github.com/ZiyuZ/Prismanta/releases)**

</div>

<p align="center">
  <img src="docs/assets/g100d-zh.gif" alt="在 G100D 模拟器中预览 Velvia 50 和 Fortia SP 50，再切换 Daydream 和 Everything Golden 两款快捷 LUT" width="720" /><br />
  <em>模拟器演示。选择 Daydream 时切换到 V-Log L，选择 Everything Golden 时切回标准。实机效果可能有所不同。</em>
</p>

## 首次安装

> [!WARNING]
> 仅支持原厂固件为 **V1.5 / MC3231** 的 Panasonic LUMIX **DC-G100D**。第三方固件可能导致相机异常或数据丢失。请先备份存储卡并充满电。写卡和工程模式通信期间请保持 USB 连接。**机身升级或恢复期间切勿关机、取出电池或存储卡。**

从 [Releases](https://github.com/ZiyuZ/Prismanta/releases) 下载 **Prismanta Studio** Windows x64 ZIP，内含 G100D 适用的 Prismanta 固件。完整解压到可写目录，运行 `prismanta-studio.exe`。在欢迎页选择「安装与管理」，或从 Studio 标题栏打开「安装向导」。

- **第一次用 Prismanta，建议先选「试用（RAM）」。** 可以先体验胶片模拟和 LUT，不改写机身系统。取出电池或相机进入深度休眠后，需要重新激活。长时间不开机时，即使电池还在，相机也可能进入深度休眠。卡上的固件和设置会保留。
- **安装（持久化）** 会在机身安装加载器。断电后仍能加载。开机时请插入装有 Prismanta 的存储卡。也可以先试用，之后再回来安装。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/wizard-zh-dark.png" />
    <img src="docs/assets/wizard-zh-light.png" alt="安装与管理向导，提供 RAM 试用、持久化安装、存储卡管理、重新激活和恢复原厂" width="800" />
  </picture>
</p>

两种安装都需要 **USB 数据线**。读卡器只用于管理已安装 Prismanta 的存储卡。

1. 将存储卡装入相机，选择安装方式。开机并连接电脑，在相机上选择 **PC (Storage)**，按 **MENU/SET** 确认。在 Studio 选择配置或要安装的资源。
2. 试用时直接选择「写入固件和资源」。持久化安装选择「下一步，准备固件」。首次需要时，Studio 从松下官网下载原厂 V1.5 包，在本机校验并准备文件。下载中断可重试续传，也可选择本地原厂 `G100DV15.zip` 或 `G100DV15.bin`。等 Studio 安全弹出存储卡，保持 USB 连接。
3. 在拍摄界面按下 **Fn4**。若屏幕左下角显示 **AEL**，表示设置正确。若未显示 AEL，请长按 Fn4 约 2 秒，选择 **AF/AE LOCK**。若长按后未显示设置菜单，请进入「自定义」→「操作」→「Fn按钮设置」→「用拍摄模式设置」，将 Fn4 设为 **AF/AE LOCK**。
4. 在 Studio 确认 Fn4 设置后，关机并保留电池。按住 **Fn4 + WB + DISP** 开机，随后松开按键。工程模式下仍可能显示拍摄画面。Studio 会自动检测相机。若出现「安装驱动」，请先阅读[驱动说明](https://github.com/ZiyuZ/Prismanta/blob/main/docs/winusb.zh-CN.md)。

<p align="center">
  <img src="docs/assets/g100d-buttons.png" alt="G100D 背面，Fn4 位于左上方，WB 和 DISP 位于右下方" width="404" /><br />
  <em>按住 Fn4 + WB + DISP 开机，进入工程模式。</em>
</p>

### 根据向导提示完成安装

- **RAM**　等 Studio 提示「激活完成」，拔下 USB 线，关机再正常开机。如果之后开机没有加载 Prismanta，请保留原卡，在向导中选择「重新激活（RAM）」，连接 USB 并按上述组合键进入工程模式，无需重写存储卡。
- **持久化**　进入「在相机上完成机身安装」后，**保持开机**，拔下 USB 线，按回放键 ▶。出现「版本升级」后，按左键选「是」，按 **MENU/SET** 确认，等待相机自动重启。首次正常加载后，Prismanta 会自动清理卡根目录的安装包。如果向导提示已安装加载器，按提示正常重启即可。

进入拍摄界面后，默认短按 **Fn4** 打开 Prismanta 菜单。若工程模式通信中断，请按向导提示重新进入工程模式。

## 机身操作

可在机身 Prismanta「设置」或 Studio「偏好」中修改菜单快捷键。更新固件时默认保留机身的快捷键设置。

- **前拨轮切换顶部分类，黄框留在当前行。** 上下键移动黄框，左右键或后拨轮调整框内的选项。只有一行可调时，两个拨轮都控制这一行。也可以直接点按屏幕。
- 「设置 → 启动 → 菜单入口」默认为「上次位置」。重新打开菜单时会回到上次的页面和黄框位置。关机或重新加载固件后，从主菜单开始。
- 选择「胶片模拟」或「LUT」，按 **MENU/SET** 进入。按上切换到分类，按下回到列表。
- 按 **Fn1** 微调当前效果。支持多种扫描版本的胶片可在「版本」中切换。按 **MENU/SET** 或半按快门应用并退出，按返回键撤销当前操作。
- 胶片和 LUT 每次只启用一种。选择「无胶片模拟」或「无 LUT」即可关闭对应效果。
- 首次进入「设置」时选中中间一行。按上选分类，按下改数值。按 **MENU/SET** 进入下一行，在数值行按 **MENU/SET** 应用并退出。按返回键撤销。按 **DISP** 展开或收起当前选项的说明。版本号在「固件」分类下查看。

### 画幅和日期印记

打开「画面」，转动前拨轮切换「画幅」和「日期印记」。按 **Fn1** 隐藏菜单取景，按 **MENU/SET** 确认。

| 2.39:1 取景框 | 经典橙日期印记 · 中号 |
| --- | --- |
| <img src="docs/assets/aspect-guide.png" alt="雪山取景示例，细线和黄色角标标出画幅" width="440" /> | <img src="docs/assets/date-stamp.png" alt="海边日落成片示例，右下角印有橙色日期" width="440" /> |

- **画幅**　取景时，细线和黄色角标标出保留范围，框外画面仍然可见。拍照时，框外区域默认填黑，也可以在「JPEG 边框颜色」里改成白色。选「原比例」不加边。
- **日期印记**　选择经典橙、柔红或暖黄即可开启。可以调整字体、日期格式、字号（小、中、大）和位置。日期取自机身时钟，只印在 JPEG 上，取景时不显示。

取景框默认按 4:3 显示，处理照片后会根据实际照片比例校准。**JPEG 的像素尺寸不变，黑边或白边会覆盖照片边缘。** 想保留完整画面，建议拍摄 RAW+JPEG。

## 通过 Studio 管理相机

用 USB 连接相机并选择 **PC (Storage)**。如果机身设置与上次同步时不同，标题栏的同步图标会亮起。点击图标查看差异，选择「采用相机设置」可将机身上的修改带回 Studio。要把 Studio 中的胶片、快捷 LUT 和偏好同步到机身，请选择「写入相机」。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/studio-zh-dark.png" />
    <img src="docs/assets/studio-zh-light.png" alt="Studio 主页，显示原图与胶片效果的对比滑块、胶片模拟和快捷 LUT" width="900" />
  </picture>
</p>

Studio 内置 101 款胶片模拟，默认勾选 47 款。在「胶片模拟」中，可以按名称、缩写或品牌搜索。试试输入 `NC`（胶卷上的标记）或 `CN`（名称首字母）查找 Classic Neg，也可以输入 `柯达 400` 组合搜索。

相机资源库最多容纳 1,024 项。每个胶片扫描版本和每款 LUT 各占一项，全部内置资源共占 524 项。如果卡上已有的资源超出上限，请先用 Studio v0.4.1 减少勾选并同步，再升级。

**GR Positive** 使用理光 GR III 实拍色卡重新拟合，修正了旧版中间调亮度反转的问题。如果卡上已有旧版，点击「与相机同步」，核对「胶片色表 · GR Positive」后选择「写入相机」。无需重装固件。

**Fortia SP 50** 已加入精选，适合拍花卉和蓝天。它和富士 X-T6 的 [FORTE CHROME](https://www.fujifilm-x.com/global/products/film-simulation/forte-chrome/) 都以 Fortia SP 反转片为原型。Prismanta 使用第三方模拟，效果与富士机内模式会有差异。想要更暖的日常色调可以试试 **ColorPlus 200**，偏好自然肤色可以试试 **Kodak E100G**。

### 浏览和整理 LUT

Studio 和机身按日常、人像、风景、夜景、电影感、创意和黑白整理 LUT。分类由 Prismanta 根据拍摄用途和效果编排，与输入照片格调相互独立。点击工具栏中的照片缩略图选择内置照片，或通过「打开照片」载入自己的照片，即可在同一张照片上对比不同 LUT。主页、胶片模拟和 LUT 库共用所选照片。

「LUT 库」默认打开「发现」，展示 LUMIX Lab 官方的综合、照片和视频周榜、月榜。右上角可切换全球、亚洲、美洲或欧洲。每榜先展示前五名，点击榜名或「查看全部」可浏览前 50 名、在榜内搜索或批量加入。筛选后保留官方名次，下载图标旁的数字是累计下载量。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/discover-zh-dark.webp" />
    <img src="docs/assets/discover-zh-light.webp" alt="LUMIX Lab 官方热榜，展示综合、照片和视频的周榜与月榜" width="900" />
  </picture>
</p>

打开「发现」时，Studio 会在榜单超过 6 小时未更新时自动刷新。也可以点击右上角的刷新按钮更新榜单和下载量。离线时使用上次保存的榜单，首次离线使用内置榜单。

想在同一张照片上比较多款效果时，切换到「全部 LUT」。可以按分类筛选，按名称或下载量排序。「发现」和「全部 LUT」各自保留搜索条件，共用自动切换格调的筛选设置。

打开 LUT 可离线查看基础照片格调和中英文作者介绍。在选图菜单中选择「作者样片」可下载并缓存原图和成片。「自动选图」优先使用已缓存的作者原图，没有时按 LUT 匹配内置照片。「发现」详情页可对比作者的原图和成片，「我的 LUT」在原图上实时预览调整效果。

勾选「仅显示可自动切换格调的 LUT」可筛出支持自动切换的项目。在「我的 LUT」中，可为每款 LUT 单独选择「机身格调」，同步后生效。标有「近似」的 LUT 会使用相近的格调，标有「待指定」的 LUT 默认保持机身当前格调。

**V-Log L 自动切换（实验功能）**　在机身格调设为「默认」时，选择带 VLOG 标记的 LUT，固件会尝试切换到 V-Log L。已使用 V-Log L 的自定义格调会保留。关闭 LUT 后恢复原格调，录制期间暂缓切换和恢复。首次试用请先将 ISO 设为 400 或更高，拍摄前核对格调、曝光和视频亮度范围。机身是否自动调整 ISO 和亮度范围仍待验证。若要手动控制，请在「我的 LUT」选择「保持机身当前格调」。未检测到原生 Log 时，固件为 V-Log 输入做近似转换。

点击 **＋** 添加到「我的 LUT」，也可以在该页导入 `.cube` 或包含它们的 ZIP 文件。勾选要同步到相机的 LUT，拖动调整顺序，点击图钉加入快捷列表。G100D 使用 9³ 色表，实际效果可能与作者样片不同。

「精选」按本版内置的 LUMIX Lab 全球综合周榜顺序，选取支持自动切换机身格调的前 37 款 LUT，前 6 款放入快捷列表。Daydream 和 Sunset Hour 使用 V-Log L。刷新「发现」不会改变精选或你的列表。

已有用户可以在「偏好 → 资源选择 → 同步到相机的 LUT」一行点击「精选」，再同步到相机。其他 LUT 和已有调整会保留在 Studio 中。

「偏好 → 恢复默认资源与偏好」会重置 Studio 中的胶片、LUT 和机身偏好，移除额外添加和导入的条目。原始文件保留，相机仅在同步后更新。

要从首次启动重新开始，在「偏好」中选择「清空本地配置」。确认后，Studio 会清空导入记录、同步记录和所有偏好，丢弃未同步的更改并返回欢迎页。若旧配置导致程序无法打开，可运行 `prismanta-studio.exe --reset`。仅想临时使用默认配置时，运行 `prismanta-studio.exe --fresh`。

## 更新与管理存储卡

Studio 默认在启动时检查更新，也可以在「偏好」中选择「检查更新」。完整更新包包含 Studio 和同版本的 Prismanta 固件，无需另下固件包。更新前请保存或同步修改，完成后 Studio 会自动重启。

**下载线路**　在「偏好 → 下载线路」中可选「自动」「仅 GitHub」「镜像优先」或「自定义」。自动模式先尝试 GitHub，连接不畅时改用第三方镜像 [GH-Proxy](https://gh-proxy.com/docs/github-accelerator)（`gh-proxy.org`），24 小时内优先使用最近成功的自动线路。镜像优先和自定义线路失败后会尝试 GitHub。自定义地址应为可拼接完整 GitHub 链接的 HTTPS 前缀。下载中断后可续传，取决于服务器支持。

镜像仅用于下载 Prismanta 更新包。检查版本和获取 SHA-256 校验值仍需访问 GitHub API，校验不符的文件会被丢弃。松下原厂固件的下载不受线路设置影响。

**更新卡上固件**　更新 Studio 不会自动改写存储卡。连接相机后，在提示中选择「立即更新」，或打开「安装向导 → 更新与管理存储卡」。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/card-zh-dark.png" />
    <img src="docs/assets/card-zh-light.png" alt="从 0.2.2 更新至 0.3.0，默认保留配置，另可选择清除配置并更新" width="900" />
  </picture>
</p>

1. 用 USB 连接相机并选择 **PC (Storage)**，或将已安装的卡插入读卡器，点击「使用读卡器」并选择卡的根目录。
2. 核对盘符及版本，点击「保留配置并更新」。重写同一版本时，点击「保留配置并重写」。需要停用、重新启用、回退至备份或清理更新包时，打开下方的「更多操作」。
3. 相机直连时，按向导提示拔线，回到取景画面后稍等片刻。若未自动加载，打开 Prismanta 菜单，选择「设置 → 固件 → 重新加载固件」。使用读卡器时，先安全弹出存储卡，关机装卡后再开机。

在机身「设置 → 固件 → 加载新固件」中，可选择「回到取景时」（默认）或「打开菜单时」自动加载，也可选「仅提示」或「关」。更新时保留已有设置。

如果要恢复默认值，选择「清除配置并更新…」或「清除配置并重写…」，核对提示后点击「清除配置并写入」。相机和 Studio 将恢复当前 Studio 内置的精选胶片、LUT 和默认机身偏好，菜单语言跟随 Studio，快捷键恢复为短按 Fn4。额外添加的 LUT 和未同步的调整会从 Studio 中移除，照片和源文件不变。写入完成后按向导安全弹出，拔线后直接关机再开机，避免旧菜单保存过期配置。

## 卸载

**移除持久化加载器**　请在「安装向导」选择「恢复原厂系统（卸载）」。充满电，插入经相机格式化的存储卡，通过 USB 连接相机并选择 **PC (Storage)**。Studio 会准备恢复文件，并将卡上已有的 Prismanta 资源和设置归档。

按向导提示拔线，**关机再开机**，按回放键 ▶，选「是」并按 **MENU/SET**。等待自动重启后，保留同一张卡并重新连接 **PC (Storage)**，选择「清理恢复文件」。Studio 会核对存储卡和恢复文件，保留照片和归档。若选择「稍后清理」，请在恢复完成后删除卡根目录的 `G100DV15.bin`，避免再次出现升级提示。

**解除 RAM 激活**　安全弹出并拔线，关机后等待指示灯熄灭，再取出并装回电池。

**仅移除卡上文件**　在「更新与管理存储卡」打开「更多操作 → 移除固件…」。Studio 会删除主程序并把其余资源与设置归档到卡上的 `PRISM-backup-日期-时间` 文件夹。此操作不会移除机身中的持久化加载器。

## 致谢

感谢 [LUMIX Lab](https://www.panasonic.com/global/consumer/lumix/lumix-lab.html) 社区的创作者。LUT 和样片的作者见 Studio 中的作品详情。

感谢 João Almeida 和 [t3mujinpack](https://github.com/t3mujinpack/t3mujinpack) 贡献者以 [MIT 许可](third_party/t3mujinpack/LICENSE) 开放胶片模拟色表。Prismanta 将其中的 Fortia SP 50、ColorPlus 200 和 Ektachrome 100 G 等色表转换为 G100D 使用的格式。部分胶片数据也来自 NOVA。

**GR 系列**　感谢 [bastibe 提供的 GR III 色卡照片](https://github.com/bastibe/Darktable-Film-Simulation-Panel/tree/d6effd55cf37ce208c24cf8d072ac14028ca289b/styles_source)。Prismanta 对比同一次曝光的标准和正片模式，拟合出 GR Positive 色表。GR Negative 使用 [ColorReps 的负片 LUT](https://colorreps.com/lut/ricoh-gr-negative-film)，GR 高反差黑白使用 Prismanta 自行设计的曲线。三款均为第三方模拟。

Prismanta 自有代码采用 [MIT 许可](LICENSE)。NOVA 的相关代码和资源适用 [MIT 与 Commons Clause 附加条款](third_party/nova/LICENSE)。字体使用 Noto Sans SC 和 Barlow Condensed，参考照片来自 Unsplash 和 [Wikimedia Commons](https://github.com/ZiyuZ/Prismanta/blob/main/studio/assets/samples/CREDITS.md)。

特别感谢 [frxncyyy/nova](https://github.com/frxncyyy/nova) 和 [SodaPromise/nova-on-g100d](https://github.com/SodaPromise/nova-on-g100d) 两个项目的贡献者，前者开发了 NOVA 固件，后者将它移植到了 LUMIX G100D。
