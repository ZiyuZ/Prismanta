# Prismanta 使用指南

[返回项目主页](../README.zh-CN.md) · [English](guide.md)

> [!WARNING]
> 仅支持原厂固件为 **V1.5 / MC3231** 的 Panasonic LUMIX **DC-G100D**。第三方固件可能导致相机异常或数据丢失。请先备份存储卡并充满电。写卡和工程模式通信期间请保持 USB 连接。**机身升级或恢复期间切勿关机、取出电池或存储卡。**

<a id="stock"></a>

## 查看或升级原厂固件

在 DC-G100D 上按 **MENU/SET → 设置（扳手）→ 版本显示**，查看机身版本。已是 V1.5 可直接安装 Prismanta。高于 V1.5 请勿降级。

如果低于 V1.5，在 Studio「安装与管理」中点击「如何查看或升级原厂固件？」。按向导下载[松下原厂固件](https://av.jpn.support.panasonic.com/support/global/cs/dsc/download/fts/dl/g100d.html)，或选择原版 `G100DV15.zip` / `G100DV15.bin`。通过 USB 或读卡器连接在这台相机上格式化过的卡，核对盘符后写入。此步骤只复制原厂升级包。

安全弹出并断开 USB，关机时装好存储卡。开机按回放键，确认升级至 V1.5。等待升级完成并重启，核对机身版本，再按向导清理升级文件。返回「安装与管理」即可试用或安装 Prismanta。

<a id="install"></a>

## 连接相机、进入工程模式和完成安装

从 [Releases](https://github.com/ZiyuZ/Prismanta/releases) 下载 **Prismanta Studio** Windows x64 ZIP，内含 G100D 适用的 Prismanta 固件。完整解压到可写目录，运行 `prismanta-studio.exe`。在欢迎页选择「安装与管理」，或从 Studio 标题栏打开「安装向导」。

- **第一次用 Prismanta，建议先选「试用（RAM）」。** 可以先体验胶片模拟和 LUT，不改写机身系统。取出电池或相机进入深度休眠后，需要重新激活。长时间不开机时，即使电池还在，相机也可能进入深度休眠。卡上的固件和设置会保留。
- **安装（持久化）** 会在机身安装加载器。断电后仍能加载。开机时请插入装有 Prismanta 的存储卡。也可以先试用，之后再回来安装。

试用和持久化安装都需要 **USB 数据线**。

1. 将存储卡装入相机，选择安装方式。开机并连接电脑，在相机上选择 **PC (Storage)**，按 **MENU/SET** 确认。在 Studio 选择配置或要安装的资源。
2. 试用时直接选择「写入固件和资源」。持久化安装选择「下一步，准备固件」。首次需要时，Studio 从松下官网下载原厂 V1.5 包，在本机校验并准备文件。下载中断可重试续传，也可选择本地原厂 `G100DV15.zip` 或 `G100DV15.bin`。等 Studio 安全弹出存储卡，保持 USB 连接。
3. 在拍摄界面按下 **Fn4**。若屏幕左下角显示 **AEL**，表示设置正确。若未显示 AEL，请长按 Fn4 约 2 秒，选择 **AF/AE LOCK**。若长按后未显示设置菜单，请进入「自定义」→「操作」→「Fn按钮设置」→「用拍摄模式设置」，将 Fn4 设为 **AF/AE LOCK**。
4. 在 Studio 确认 Fn4 设置后，关机并保留电池。按住 **Fn4 + WB + DISP** 开机，随后松开按键。工程模式下仍可能显示拍摄画面。Studio 会自动检测相机。若出现「安装驱动」，请先阅读[驱动说明](https://github.com/ZiyuZ/Prismanta/blob/main/docs/winusb.zh-CN.md)。

<p align="center">
  <img src="assets/g100d-buttons.png" alt="G100D 背面，Fn4 位于左上方，WB 和 DISP 位于右下方" width="404" /><br />
  <em>按住 Fn4 + WB + DISP 开机，进入工程模式。</em>
</p>

### 根据向导提示完成安装

- **RAM**　等 Studio 提示「试用激活成功」，拔下 USB 线，关机再正常开机。如果之后开机没有加载 Prismanta，请保留原卡，在向导中选择「重新激活（RAM）」，连接 USB 并按上述组合键进入工程模式，无需重写存储卡。
- **持久化**　进入「在相机上完成机身安装」后，**保持开机**，拔下 USB 线，按回放键 ▶。出现「版本升级」后，按左键选「是」，按 **MENU/SET** 确认，等待相机自动重启。首次正常加载后，Prismanta 会自动清理卡根目录的安装包。如果向导提示已安装加载器，按提示正常重启即可。

<a id="picture"></a>

## 查看取景框和日期印记示例

| 2.39:1 取景框 | 经典橙日期印记 · 中号 |
| --- | --- |
| <img src="assets/aspect-guide.png" alt="雪山取景示例，细线和黄色角标标出画幅" width="440" /> | <img src="assets/date-stamp.png" alt="海边日落成片示例，右下角印有橙色日期" width="440" /> |

- **画幅**　取景时，细线和黄色角标标出保留范围，框外画面仍然可见。JPEG 按取景框直接裁切。机身按编码块对齐，实际比例可能略有偏差。选「原比例」保留完整画面。
- **日期印记**　选择经典橙、柔红或暖黄即可开启。可以调整字体、日期格式、字号（小、中、大）和位置。日期取自机身时钟，只印在 JPEG 上，取景时不显示。

<a id="lut"></a>

## LUMIX Lab 榜单、作者样片和自动切换格调

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/discover-zh-dark.webp" />
    <img src="assets/discover-zh-light.webp" alt="LUMIX Lab 官方热榜，展示综合、照片和视频的周榜与月榜" width="900" />
  </picture>
</p>

点击「发现」右上角的刷新按钮可更新当前地区的热榜和下载量。「LUMIX Lab」的刷新按钮只更新下载量。Studio 会保存刷新结果和时间，打开页面或切换地区时只读取本地数据。

打开 LUT 可离线查看基础照片格调和中英文作者介绍。在选图菜单中选择「作者样片」可下载并缓存原图和成片。「自动选图」优先使用已缓存的作者原图，没有时按 LUT 匹配内置照片。「发现」详情页可对比作者的原图和成片，「我的 LUT」在原图上实时预览调整效果。

**风格模拟**　内置 26 款 LUT，可按厂商筛选。点击缩略图可拖动分界线对比原图，点击 ＋ 加入「我的 LUT」。批量加入只添加筛选结果中尚未加入的 LUT。同步后在机身 LUT 菜单的「电影感」分类中选择，格调保持「默认」即可自动切换到 V-Log L。

点击「随机照片」可重新分配 15 张内置样片。选择单张照片、打开自己的照片，或在详情页选择「固定这张」，即可用同一张照片比较不同效果。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/cinema-zh-dark.webp" />
    <img src="assets/cinema-zh-light.webp" alt="风格模拟页面的厂商筛选和 LUT 预览" width="900" />
  </picture>
</p>

色表来源为 [ARRI LogC3](https://www.arri.com/en/software/postproduction-software/legacy/lut-generator)、[ARRI Look Library](https://www.arri.com/en/learn/image-science/arri-look-files) 和 [Panasonic VariCam](https://pro-av.panasonic.net/en/products/cinema_cameras/previous_models/lut/)。ARRI 的 Rec.709 转换按 V-Gamut 和 LogC3 EI 800 适配，VariCam 使用 V-Log E-E 版本。

[Leica](https://leica-camera.com/en-US/photography/cameras/sl/sl3-black/downloads) 使用 L-Log / BT.2020，[Sony Cine](https://sony-cinematography.com/resources/luts/) 使用 S-Log3 / S-Gamut3.Cine。Hasselblad 分类收录了大疆为哈苏相机提供的 [Mavic 3 Vivid](https://www.dji.com/downloads/softwares/transcoding-mavic-3) 和 [Mavic 4 Pro 标准、Vivid](https://www.dji.com/lut)（D-Log / D-Gamut），不代表哈苏 X 系列 HNCS。这些色表均已适配 V-Log L，Studio 预览仅供参考。

**更新色表**　在「更新与管理存储卡」中选择「保留配置并更新」，向导会自动更新卡上的旧版内置 LUT，保留排序、收藏和调节参数。自定义 LUT 不受影响。此前自行导入的 LUT 如需使用新算法，请重新导入原始 `.cube` 文件。

勾选「仅显示可自动切换格调的 LUT」可筛出支持自动切换的项目。在「我的 LUT」中，可为每款 LUT 单独选择「机身格调」，同步后生效。标有「近似」的 LUT 会使用相近的格调，标有「待指定」的 LUT 默认保持机身当前格调。

**V-Log L 自动切换（实验功能）**　在机身格调设为「默认」时，选择带 VLOG 标记的 LUT，固件会尝试切换到 V-Log L。已使用 V-Log L 的自定义格调会保留。关闭 LUT 后恢复原格调，录制期间暂缓切换和恢复。首次试用请先将 ISO 设为 400 或更高，拍摄前核对格调、曝光和视频亮度范围。机身是否自动调整 ISO 和亮度范围仍待验证。若要手动控制，请在「我的 LUT」选择「保持机身当前格调」。未检测到原生 Log 时，固件为 V-Log 输入做近似转换。

<a id="library"></a>

## 选择精选 LUT、恢复默认值或重置 Studio

在「偏好 → 资源选择」点击「精选和收藏」，再同步到相机。已收藏的胶片和 LUT 会一起保留，原有排序和微调不变。只有点击收藏一栏的「恢复推荐」才会重新分配收藏。

在单款胶片或 LUT 上点击「重置」，同步后会关闭该效果的 JPEG 颗粒、黑柔和光晕。若要沿用相机上的值，请为对应选项选择「保留」。

「偏好 → 恢复默认资源与偏好」会重置 Studio 中的胶片、LUT 和机身偏好，移除额外添加和导入的条目。原始文件保留，相机仅在同步后更新。

要从首次启动重新开始，在「偏好」中选择「清空本地配置」。确认后，Studio 会清空导入记录、同步记录和所有偏好，丢弃未同步的更改并返回欢迎页。若旧配置导致程序无法打开，可运行 `prismanta-studio.exe --reset`。仅想临时使用默认配置时，运行 `prismanta-studio.exe --fresh`。

## 收藏、同步与弹出

请用同一版本的 Studio 和机身 Prismanta 固件管理收藏。旧版可能在保存设置时清除胶片收藏。升级 Studio 后，先在「更新与管理存储卡」选择「保留配置并更新」。

选中胶片或 LUT 后，长按 MENU/SET 或轻触底栏的收藏提示。短按 MENU/SET 确认，按返回撤销。取消收藏后，黄色书签立即消失，卡片在确认并重新打开菜单后移出「收藏」。

首次使用时，Studio 会预先收藏 6 款胶片和 6 款 LUT。可以全部取消收藏。需要恢复时，进入「偏好」→「资源选择」，在对应行点击「恢复推荐」。只有已勾选同步的项目会加入收藏。

Studio 首页优先显示收藏，没有收藏时显示已选项目。点击缩略图预览，点击栏目标题管理资源。

再次连接同一张卡时，如果只有机身设置变化，Studio 会自动读取。两边都有改动时，点击标题栏同步图标查看差异。固件更新后可选「继续调整」。调整完点击标题栏的弹出图标，选择「同步并弹出」或「直接弹出」。看到安全弹出提示后再拔线。

<a id="downloads"></a>

## 下载线路与校验

**下载线路**　在「偏好 → 下载线路」中可选「自动」「仅 GitHub」「镜像优先」或「自定义」。自动模式先尝试 GitHub，连接不畅时改用第三方镜像 [GH-Proxy](https://gh-proxy.com/docs/github-accelerator)（`gh-proxy.org`），24 小时内优先使用最近成功的自动线路。镜像优先和自定义线路失败后会尝试 GitHub。自定义地址应为可拼接完整 GitHub 链接的 HTTPS 前缀。下载中断后可续传，取决于服务器支持。

镜像仅用于下载 Prismanta 更新包。检查版本和获取 SHA-256 校验值仍需访问 GitHub API，校验不符的文件会被丢弃。松下原厂固件的下载不受线路设置影响。

<a id="reset"></a>

## 清除配置并恢复默认资源

如果要恢复默认值，选择「清除配置并更新…」或「清除配置并重写…」，核对提示后点击「清除配置并写入」。相机和 Studio 将恢复当前 Studio 内置的精选胶片、LUT 和默认机身偏好，菜单语言跟随 Studio，快捷键恢复为短按 Fn4。额外添加的 LUT 和未同步的调整会从 Studio 中移除，照片和源文件不变。写入完成后按向导安全弹出，拔线后直接关机再开机，避免旧菜单保存过期配置。
