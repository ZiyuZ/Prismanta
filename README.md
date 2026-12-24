<div align="center">

# Prismanta · Film Simulation and LUT Firmware for the LUMIX G100D

Prismanta adds 21 film simulations and support for custom LUTs to the LUMIX G100D, with live previews on the camera.

**English** · [简体中文](README.zh-CN.md) · [Downloads and release notes](https://github.com/ZiyuZ/Prismanta/releases)

<img src="docs/assets/g100d-en.jpg" alt="The G100D film selector in the Prismanta simulator" width="720" />

*Simulator preview · The camera display and final image may differ.*

</div>

## Choose a look on the camera

Press your shortcut, turn a dial to choose Film Simulation, LUT or Settings, and press MENU/SET. After you apply a look, the shortcut returns to that picker until you power off. Press Back to return to the main menu.

| Control | Choose a look | Fine tuning |
| --- | --- | --- |
| Front dial or up/down | Switch categories | Choose a parameter |
| Rear dial or left/right | Preview a look | Adjust the value |
| Fn1 | Fine-tune the current look | — |
| Fn2 / Fn3 | Previous / next page | — |
| DISP | Hide or show the menu | Hide or show the menu |
| MENU/SET or half-press shutter | Apply and exit | Apply and exit |
| Back | Cancel preview and return to the main menu | Cancel adjustments and return to the picker |

You can disable half-press exit in Settings. Choose **No Film Simulation** or **No LUT** to disable the corresponding effect. You can apply LUTs directly from any category. Hold MENU/SET to pin or unpin a LUT, then press MENU/SET to save.

- **Film simulations** — All 21 stocks are available, including Classic Neg, Portra 400 and Acros 100. Put your favorites first.
- **Custom LUTs** — Import your own `.cube` files and keep them on the SD card. Use one film or LUT at a time.
- **Fine tuning** — Adjust strength, warmth, tint and contrast. Each film and LUT remembers its own settings.

## First installation

> **Alpha testing.** Only for the Panasonic LUMIX **DC-G100D** running stock firmware **V1.5 / MC3231**. This is third-party firmware. Back up the SD card, charge the battery and keep the camera connected during writes.

1. Download the **Prismanta Studio** Windows x64 ZIP from [Releases](https://github.com/ZiyuZ/Prismanta/releases). It includes G100D firmware, so you only need one download. If no package is listed yet, please wait for the first test release.
2. Extract the entire ZIP to a writable folder, run `prismanta-studio.exe` and choose **Install firmware**.
3. Connect the camera with a USB data cable and choose **PC (Storage)**. Review the version, confirm the write and follow the wizard through activation. Leave the SD card in the camera.

Use Studio to preview looks, reorder films, manage LUTs and set the camera shortcut. Connect over USB, select **Apply to camera** in the title bar and confirm the changes in the editor.

## Updates

Studio and G100D firmware ship separately. Studio checks both on launch. You can also check in **Preferences**.

- **G100D firmware** — Studio downloads the update to your computer. Connect the camera, choose **Update firmware** in the title bar and confirm the write. Eject safely and restart the camera. The SD card version describes the file on the card. Check the running version in Prismanta settings on the camera after restarting.
- **Studio** — Sync pending changes, then choose **Update and restart** to replace the application.

## Credits

Prismanta's own code is licensed under MIT. Film data draws on t3mujinpack and [NOVA](https://github.com/frxncyyy/nova). NOVA components are subject to the [MIT license with the Commons Clause](https://github.com/ZiyuZ/Prismanta/blob/main/third_party/nova/LICENSE). Fonts include Noto Sans SC and Barlow Condensed. Preview photos come from Unsplash.
