<div align="center">

# Prismanta · Firmware for the LUMIX G100D

**Add 21 film simulations and custom LUTs to your G100D. Turn the dial to preview each look in live view.**

**English** · [简体中文](README.zh-CN.md) · [Downloads and release notes](https://github.com/ZiyuZ/Prismanta/releases)

<img src="docs/assets/g100d-en.jpg" alt="The G100D film selector in the Prismanta simulator" width="720" />

*Simulator preview · The camera display and final image may differ.*

</div>

## Choose a look on the camera

Press your shortcut to open the menu. Turn the front dial to switch between film, LUTs, tuning and settings. Turn the rear dial to preview a look and press MENU/SET to confirm. Select **No Film Simulation** or **No LUT** to turn the effect off.

- **Film simulations** — All 21 stocks are available, including Classic Neg, Portra 400 and Acros 100. Put your favorites first.
- **Custom LUTs** — Import your own `.cube` files and keep them on the SD card. Use one film or LUT at a time.
- **Fine tuning** — Adjust strength, warmth, tint and contrast. Each film and LUT remembers its own settings.

## First installation

> **Alpha testing.** Only for the Panasonic LUMIX **DC-G100D** running stock firmware **V1.5 / MC3231**. This is third-party firmware. Back up the SD card, charge the battery and keep the camera connected during writes.

1. Download the **Prismanta Studio** Windows x64 ZIP from [Releases](https://github.com/ZiyuZ/Prismanta/releases). It includes G100D firmware, so you only need one download. If no package is listed yet, please wait for the first test release.
2. Extract the entire ZIP to a writable folder, run `prismanta-studio.exe` and choose **Install firmware**.
3. Connect the camera with a USB data cable and choose **PC (Storage)**. Review the version, confirm the write and follow the wizard through activation. Leave the SD card in the camera.

Use Studio to preview looks, reorder films, manage LUTs and set the camera shortcut. Sync your changes over USB.

## Updates

Studio and G100D firmware ship separately. Studio checks both on launch. You can also check in **Preferences**.

- **G100D firmware** — Studio downloads the update to your computer. Connect the camera, choose **Update firmware** in the title bar and confirm the write. Eject safely and restart the camera. The SD card version describes the file on the card. Check the running version in Prismanta settings on the camera after restarting.
- **Studio** — Sync pending changes, then choose **Update and restart** to replace the application.

## Credits

Prismanta's own code is licensed under MIT. Film data draws on t3mujinpack and [NOVA](https://github.com/frxncyyy/nova). NOVA components are subject to the [MIT license with the Commons Clause](https://github.com/ZiyuZ/Prismanta/blob/main/third_party/nova/LICENSE). Fonts include Noto Sans SC and Barlow Condensed. Preview photos come from Unsplash.
