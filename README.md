<div align="center">

# Prismanta · Film Simulation and LUT Firmware for the LUMIX G100D

Prismanta adds 21 film simulations and support for custom LUTs to the Panasonic LUMIX G100D.

**English** · [简体中文](README.zh-CN.md) · [Downloads and release notes](https://github.com/ZiyuZ/Prismanta/releases)

<img src="docs/assets/g100d-en.jpg" alt="Film categories and the film picker in the G100D simulator, with Classic Neg selected" width="720" />

*Simulator preview. The camera display and final image may differ.*

</div>

> **Alpha** · Only for the Panasonic LUMIX **DC-G100D** running stock firmware **V1.5 / MC3231**. Installation requires a Windows x64 PC, a USB data cable and an SD card in the camera. You can leave the card in the camera throughout setup.

## Choose a look on the camera

By default, press **Fn4** briefly to open Prismanta. Turn a dial to choose **Film Simulation**, **LUT** or **Settings**, then press **MENU/SET**.

For example, open Film Simulation, turn the front dial to **Negative**, and turn the rear dial to **Portra 400**. Half-press the shutter to apply the look and return to shooting. **Until you power off, the shortcut takes you straight back to that category and film.** To switch to LUTs, press Back to return to the main menu.

| Control | Choose a look | Fine tuning |
| --- | --- | --- |
| Front dial or up/down | Switch categories | Choose a parameter |
| Rear dial or left/right | Preview a look | Adjust the value |
| Fn1 | Fine-tune the current look | — |
| Fn2 / Fn3 | Previous / next page | — |
| DISP | Hide or show the menu | Hide or show the menu |
| MENU/SET or half-press shutter | Apply and exit | Apply and exit |
| Back (Delete button) | Cancel preview and return to the main menu | Cancel adjustments and return to the picker |

- **Film simulations and LUTs** work one at a time. To restore the original colors, choose **No Film Simulation** or **No LUT** in the active picker.
- **Quick LUTs** are optional. You can apply a LUT directly from any category. Hold MENU/SET to pin or unpin the selected LUT, then press MENU/SET briefly to save.
- **Fine tuning** saves strength, warmth, tint and contrast separately for each film and LUT. Press Playback on the tuning screen to reset the adjustments.
- **Settings** lets you assign a short or long press of Fn1–Fn4, MENU/SET or DISP to open Prismanta. You can also choose whether to restore the last look at startup and whether a half-press of the shutter exits the menu.

## First installation

Prismanta is third-party firmware. Back up your SD card and charge the battery before you begin. Keep USB connected during writes and activation until the wizard prompts you to unplug.

1. Download the **Prismanta Studio** Windows x64 ZIP from [Releases](https://github.com/ZiyuZ/Prismanta/releases). It includes the G100D firmware. Extract the entire ZIP to a writable folder, run `prismanta-studio.exe` and choose **Install Prismanta firmware**.
2. Connect the camera via USB and select **PC (Storage)** on the camera. Check the model and version, then click **Write firmware and library**. Wait for Studio to confirm safe ejection before unplugging USB.
3. In shooting mode, check that **Fn4** is assigned to **AF/AE LOCK**. If Fn4 already shows **AFL/AEL**, continue to the next step. If holding Fn4 does not open the settings, go to **Custom → Operation → Fn Button Set → Setting in REC mode** and change Fn4 there.
4. Switch the camera off. Hold **Fn4 + WB + DISP** while switching it on. Release the buttons and reconnect USB. The normal shooting screen may still appear in service mode. Once Studio detects the camera, click **Finish installation**.
5. When the wizard reports that installation is complete, unplug USB and switch the camera off and back on normally. Look for **Prismanta loaded**, then press your shortcut to open the menu.

## Manage the camera in Studio

Connect the camera via USB and select **PC (Storage)**. Studio reads the camera settings. You can drag films into a new order, import `.cube` files, organize Quick LUTs and edit camera preferences.

When you have pending changes, **Apply to camera** appears in the title bar. Click it and confirm the write in the current editor. If the settings on the camera have also changed, Studio reports a conflict. **Discard edits and reload** replaces your pending edits with the camera settings.

## Update the firmware

**New firmware takes effect the next time you turn on the camera.** Studio writes the update to the SD card. The current firmware continues to run until you switch the camera off.

1. Connect the camera and select **PC (Storage)**. Click **Update firmware** in the Studio title bar, then confirm **Update firmware and library**.
2. Wait for safe ejection, unplug USB and switch the camera off and back on. A normal update requires no button combination, reactivation or battery removal.
3. Open **Settings** in Prismanta on the camera to see the running version at the top. If the firmware did not load, choose **Didn't load after restart? Reactivate** in the wizard.

In Studio, **Camera SD card** identifies the file on the card. **Last startup** shows the most recent boot record from the camera. You can see it in **Preferences** the next time you connect.

Studio and firmware ship separately. Studio checks for both updates at launch. You can also check in **Preferences**. To update Studio, apply pending edits first, then choose **Update and restart**.

## Credits

Prismanta's own code is licensed under MIT. Film data draws on t3mujinpack and NOVA. NOVA components are subject to the [MIT license with the Commons Clause](third_party/nova/LICENSE). Fonts include Noto Sans SC and Barlow Condensed. Preview photos come from Unsplash.

Special thanks to [frxncyyy/nova](https://github.com/frxncyyy/nova) for the original NOVA firmware and to [SodaPromise/nova-on-g100d](https://github.com/SodaPromise/nova-on-g100d) for bringing NOVA to the LUMIX G100D.
