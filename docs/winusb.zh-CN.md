# Windows 工程模式 USB 驱动

[English](winusb.md)

Windows 10/11 x64 自带 WinUSB。首次连接时，Studio 可能需要将它绑定到 G100D 的工程接口。正常使用只需下载 Studio ZIP。请保留系统的安全启动、驱动签名强制和防病毒设置。

## 首次连接

1. 只连接一台相机。在安装向导的工程模式步骤，如果出现「安装 USB 驱动」，请先阅读屏幕上的说明。已绑定且可正常访问的设备会跳过此步。
2. 选择「安装 USB 驱动」，在 Windows 提示中确认。仅驱动助手需要管理员权限。此操作会替换工程接口 **04DA:2370** 原有的驱动绑定，其他使用该接口的软件可能受到影响。存储模式 **04DA:2372** 不变。
3. 保持 USB 连接。Studio 将重新检测工程接口并自动开始激活。请等到提示激活完成后再拔线。Windows 保存驱动绑定，拔电池解除相机激活不会卸载电脑上的驱动。

## 权限及失败处理

如果向导提示临时信任证书，助手会在本机生成一次性密钥，只签署内置安装目录文件。释放私钥后，助手会临时将代码签名证书加入本机的「受信任的根证书颁发机构」和「受信任的发布者」，安装返回后移除。电脑上所有用户都会受到这一临时信任的影响。未经正式签名的助手可能显示「未知发布者」。请确认 Studio 来自项目发布页，再决定是否授权。

- 取消授权后可以重试。如果接口已绑定但无法打开，请退出其他相机软件，并重新检测。
- 如果安装失败，请先重试。可查看 Studio 旁的 `usb-watch.log` 和 Windows 的 `%SystemRoot%\INF\setupapi.dev.log`。受管理的电脑可能禁止安装，请联系管理员。
- 助手若意外终止或清理失败，请由管理员打开 `certlm.msc`，检查上述两个证书库。只移除可确认属于本次安装且名称为 `Prismanta G100D WinUSB (local installation)` 的证书。无法确认时请联系管理员。
- 手动备选方案为 [Zadig](https://zadig.akeo.ie/)。选择 **Options → List All Devices**，核对 USB ID 为 **04DA:2370**，选择 **WinUSB** 并安装，返回 Studio 重试。看不到这个 ID 时请停止。切勿选择 **04DA:2372**。

## 构建与发布

开发者运行 `just studio` 或 Studio 打包脚本时，构建脚本会使用本地 Inf2Cat 或下载固定版本的微软 WDK 工具，生成仅匹配 `USB\VID_04DA&PID_2370` 的目录文件。助手包含 INF 和 CAT，Studio 包含助手。ZIP 不附带 WDK、WinUSB 系统文件、Zadig 或 libwdi。直接运行 go build 不会嵌入安装助手。如需一键绑定，请使用 Studio 构建脚本。

本地签名方案由 C 调用 Windows API 实现，未复用 [libwdi 的 LGPL 代码](https://github.com/pbatard/libwdi/wiki/Reuse)。临时解包、提权和证书库写入可能引起安全软件警报。此方案不需要开启测试模式，但尚待在默认安全策略下实机验证。受限设备可能只接受微软签名的驱动包。

公开发行建议使用正式签名目录。保持 INF 字节与发行构建一致，在受控签名环境用 Inf2Cat 生成 prismanta.cat，通过微软硬件签名流程，或使用目标系统接受的正式代码签名证书签署 CAT 并加时间戳。将签名后的文件放在构建输出目录之外，设置环境变量 `PRISMANTA_RELEASE_CAT` 为其绝对路径，再运行 Studio 打包脚本。脚本用 SignTool 检查签名和 INF 归属，正式包不写入临时证书。助手与 Studio 可执行文件需要分别签名才能显示已验证的发布者。证书私钥应保留在受控签名服务中。

[微软 WinUSB 安装说明](https://learn.microsoft.com/windows-hardware/drivers/usbcon/winusb-installation) · [PnP 驱动包签名要求](https://learn.microsoft.com/windows-hardware/drivers/install/pnp-device-installation-signing-requirements--windows-vista-and-later-)

## 发布前实机检查

在 Windows 10 和 11 x64 上分别使用普通账户测试。先确认未连接、存储模式、多机均不会触发提权，再测试首次绑定、取消授权后重试、设备拔出、接口占用、系统要求重启和失败恢复。成功后确认两个证书库均无残留，重启电脑并更换 USB 端口验证驱动复用，最后确认存储模式仍可挂载。离线测试无法覆盖这些行为。
