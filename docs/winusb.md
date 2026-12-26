# USB driver for service mode on Windows

[简体中文](winusb.zh-CN.md)

Windows 10 and 11 x64 include WinUSB. Studio can bind it to the G100D service interface on the first connection. The Studio ZIP includes the setup helper. Leave Secure Boot, driver signature enforcement and antivirus protection enabled.

## First connection

1. Connect one camera. If **Install USB driver** appears during the service mode step, read the notice. Studio skips this step if it can already open the WinUSB interface.
2. Select **Install USB driver** and approve the Windows prompt. Only the helper needs administrator privileges. This replaces any existing binding for **04DA:2370**, which may affect other service tools. Storage mode **04DA:2372** stays unchanged.
3. Keep USB connected. Studio checks the service interface again and starts activation automatically. Wait for Studio to confirm activation before unplugging USB. Windows saves the binding. Removing the camera battery does not remove the driver from the PC.

## Permissions and troubleshooting

When Studio displays the temporary trust notice, the helper generates a one-time local key to sign its embedded catalog. After releasing the private key it adds the code signing certificate to the local machine’s Trusted Root Certification Authorities and Trusted Publishers stores. This temporary trust affects all users of the PC. The helper removes the entries when installation returns. An unsigned helper can show an unknown publisher prompt. Confirm that Studio came from the project’s release page before approving.

- If you cancel, select **Try again**. If WinUSB is installed but the interface is unavailable, close other camera software and check again.
- If setup fails, retry first. See `usb-watch.log` beside Studio and `%SystemRoot%\INF\setupapi.dev.log` for details. Contact the administrator if a managed PC blocks installation.
- If the helper exits unexpectedly or reports a cleanup error, ask an administrator to inspect both stores in `certlm.msc`. Remove only entries named `Prismanta G100D WinUSB (local installation)` that you can identify as belonging to this installation.
- For manual recovery, use [Zadig](https://zadig.akeo.ie/). Choose **Options → List All Devices**, confirm **04DA:2370**, select **WinUSB**, install and retry in Studio. Stop if that ID is missing. Never select **04DA:2372**.

## Building and publishing

For developers, `just studio` and the Studio packaging script use Inf2Cat from PATH or fetch a pinned Microsoft WDK package. The INF matches only `USB\VID_04DA&PID_2370`. Studio embeds the helper, which embeds the INF and CAT. The ZIP excludes the WDK, WinUSB system files, Zadig and libwdi. A plain Go build omits the embedded installer. Use the Studio build script for one-click binding.

The local signing path uses Windows APIs from C and includes no [LGPL code from libwdi](https://github.com/pbatard/libwdi/wiki/Reuse). Extracting an executable, requesting elevation and changing certificate stores can trigger security alerts. The design does not require test mode. Installation under default Windows security policies still needs hardware testing. Restricted systems may require Microsoft-signed packages.

For public distribution, prefer a release-signed catalog. Generate prismanta.cat from the exact release INF with Inf2Cat. Use the Microsoft hardware signing process or a commercial code signing certificate accepted on the target systems with a trusted timestamp. Store the signed file outside the build output directory. Set `PRISMANTA_RELEASE_CAT` to its absolute path before running the Studio packaging script with SignTool on PATH. The script checks publisher trust and INF membership. This build skips local signing and certificate store changes. Sign the helper before embedding and Studio after linking for verified publisher prompts. Keep private keys in a controlled signing service.

[Microsoft WinUSB installation](https://learn.microsoft.com/windows-hardware/drivers/usbcon/winusb-installation) · [PnP signing requirements](https://learn.microsoft.com/windows-hardware/drivers/install/pnp-device-installation-signing-requirements--windows-vista-and-later-)

## Hardware checks before release

Test Windows 10 and 11 x64 with a standard account. Verify that no device, storage mode and multiple cameras never request elevation. Test first binding, UAC cancellation and retry, disconnect, a busy interface, a restart request and recovery from failure. Check both certificate stores for leftovers. Restart Windows and try another USB port to confirm reuse. Confirm that storage still mounts. Offline tests cannot establish these results.
