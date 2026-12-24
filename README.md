<p align="right"><strong>English</strong> · <a href="README.zh-CN.md">简体中文</a></p>

<div align="center">

# Prismanta

Third-party firmware for the Panasonic LUMIX G100D with 98 film simulations and custom LUT support.

<p>
  <img src="docs/assets/badges/status-alpha.svg" alt="Status: Alpha" />
  <img src="docs/assets/badges/target-g100d.svg" alt="LUMIX G100D" />
  <img src="docs/assets/badges/firmware-c11.svg" alt="Firmware · C11 + ARM Thumb-2" />
  <img src="docs/assets/badges/studio-gpui.svg" alt="Studio · Rust + GPUI Kit 1.1" />
  <img src="docs/assets/badges/license-mit.svg" alt="Prismanta code · MIT" />
</p>

**[Download](https://github.com/ZiyuZ/Prismanta/releases)**

</div>

<p align="center">
  <img src="docs/assets/g100d-en.jpg" alt="The G100D film picker in the simulator with Classic Neg selected" width="720" /><br />
  <em>Simulator preview. The camera display and final image may differ.</em>
</p>

## First installation

> [!WARNING]
> Prismanta supports only the Panasonic LUMIX **DC-G100D** running stock firmware **V1.5 / MC3231**.
>
> Third-party firmware may cause camera malfunctions or loss of data on the SD card. Before installing or updating, back up the card and charge the battery. Keep the camera on and USB connected during writes and activation.

You'll need a Windows x64 PC and a USB data cable. Leave the SD card in the camera throughout setup.

1. Download the **Prismanta Studio** Windows x64 ZIP from [Releases](https://github.com/ZiyuZ/Prismanta/releases). It includes the G100D firmware. Extract the entire ZIP to a writable folder, run `prismanta-studio.exe` and choose **Install Prismanta firmware**.
2. Connect the camera via USB and select **PC (Storage)** on the camera. Check the model and version. On a new card, choose the films and LUTs to install. The defaults include 16 films and 6 LUTs. Click **Write firmware and library**. Wait for Studio to confirm safe ejection before unplugging USB.
3. In shooting mode, press **Fn4**. If **AEL** appears at the bottom left of the screen, continue to the next step. Otherwise, hold Fn4 for about two seconds and select **AF/AE LOCK**. If the settings don’t open, go to **Custom → Operation → Fn Button Set → Setting in REC mode** and assign Fn4 there.
4. Switch the camera off. Hold **Fn4 + WB + DISP** while switching it on. Release the buttons and reconnect USB. The normal shooting screen may still appear in service mode. Once Studio detects the camera, click **Finish installation**.
5. When the wizard reports that installation is complete, unplug USB and switch the camera off and back on normally. Look for **Prismanta loaded**, then briefly press **Fn4** to open the menu.

## Camera controls

You can change the menu shortcut in Prismanta **Settings** on the camera or **Preferences** in Studio. Firmware updates preserve the camera’s shortcut. Choose **Film Simulation** or **LUT** and press **MENU/SET**.

- Use the **front dial** or up/down to switch categories and the **rear dial** or left/right to choose a look.
- Press **Fn1** to fine-tune the current look. For films with multiple scans, choose **Version** to switch between them. Press **MENU/SET** or half-press the shutter to apply and exit. Press **Back** to cancel the current change.
- Only one film simulation or LUT can be active at a time. Choose **No Film Simulation** or **No LUT** to turn it off.

## Manage the camera in Studio

Connect the camera via USB and select **PC (Storage)**. In Studio, you can reorder films, import `.cube` files, organize Quick LUTs and set the camera shortcut. Click **Apply to camera** in the title bar and confirm the write.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/studio-en-dark.png" />
    <img src="docs/assets/studio-en-light.png" alt="Prismanta Studio showing the G100D firmware version, film order, Quick LUT previews and camera preferences" width="900" />
  </picture>
</p>

## Updates

> [!IMPORTANT]
> **Upgrading from G100D firmware 0.1.7 or earlier** requires a one-time reinstall. Download the [Studio Alpha 3 ZIP](https://github.com/ZiyuZ/Prismanta/releases/tag/studio-v0.1.0-alpha.3) manually and follow the full installation wizard. The camera now loads `PRISM/FW.BIN`. Replacing the old file at the root of the card will not activate this version. Keep the existing `PRISM` folder to preserve your library and settings.

Studio checks for firmware and app updates separately at launch. You can also check in **Preferences**.

- **Camera firmware** — Connect the camera, select **PC (Storage)**, click **Update firmware** and confirm the write. After safe ejection, unplug USB and open the Prismanta menu. Starting with 0.1.8, you can try **Settings → Reload firmware** without restarting the camera. If the version shown in **Settings** hasn’t changed, switch the camera off and back on with the battery in place.
- **Studio** — Apply pending changes to the camera, then choose **Update and restart**.

## Uninstall

Disconnect USB, switch the camera off and wait for the indicator to go out. **Remove and reinsert the battery** to clear Prismanta from memory. The camera will start with its stock firmware. Your files and settings stay on the SD card. To use Prismanta again, reactivate it in Studio.

## Credits

Prismanta's own code is licensed under the [MIT License](LICENSE). Film data draws on t3mujinpack and NOVA. Thanks to ColorReps for the [GR Positive](https://colorreps.com/lut/ricoh-gr-positive-film) and [GR Negative](https://colorreps.com/lut/ricoh-gr-negative-film) LUTs, adapted to the G100D color grid. GR Hi-Contrast B&W uses a separate monochrome curve developed for Prismanta. NOVA components are subject to the [MIT license with the Commons Clause](third_party/nova/LICENSE). Fonts include Noto Sans SC and Barlow Condensed. Preview photos come from Unsplash.

Special thanks to [frxncyyy/nova](https://github.com/frxncyyy/nova) for the original NOVA firmware and to [SodaPromise/nova-on-g100d](https://github.com/SodaPromise/nova-on-g100d) for bringing NOVA to the LUMIX G100D.
