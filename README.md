<p align="right"><strong>English</strong> · <a href="README.zh-CN.md">简体中文</a></p>

<div align="center">

<h1 align="center">
  <img src="docs/assets/Prismanta-symbol.svg" width="96" alt="" /><br />
  Prismanta
</h1>

Prismanta is third-party firmware for the Panasonic LUMIX G100D. Choose your look in camera and use Studio for Windows to install Prismanta and organize films and LUTs.

<p>
  <img src="docs/assets/badges/target-g100d.svg" alt="LUMIX G100D" />
  <img src="docs/assets/badges/firmware-c11.svg" alt="Firmware · C11 + ARM Thumb-2" />
  <img src="docs/assets/badges/studio-mygo.svg" alt="Studio · Go + MyGo" />
  <img src="docs/assets/badges/license-mit.svg" alt="Prismanta code · MIT" />
</p>

**[Download Studio · Windows x64](https://github.com/ZiyuZ/Prismanta/releases/latest)** · [First installation](#first-installation) · [User guide](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.md) · [Release notes](https://github.com/ZiyuZ/Prismanta/releases)

</div>

<p align="center">
  <img src="docs/assets/g100d-en.gif" alt="The G100D simulator previews favorite films, compares Acros 100 with Fn3, then switches between Daydream and Everything Golden" width="720" /><br />
  <em>Simulator preview. Daydream switches to V-Log L and Everything Golden switches back to Standard. Results on the camera may vary.</em>
</p>

## Features

- **Film simulations** — Preview films in live view, compare scans and adjust strength and color.
- **LUTs** — Browse LUMIX Lab charts or import your own LUTs. The camera can switch Photo Style to match a LUT.
- **In-camera JPEGs** — Crop JPEGs to the framing guides. Add grain, diffusion, halation or a date stamp.
- **Camera management** — Preview looks, organize favorite films and LUTs, sync camera settings and update the SD card in Studio.

## First installation

> [!WARNING]
> Prismanta supports only the Panasonic LUMIX **DC-G100D** running stock firmware **V1.5 / MC3231**. Third-party firmware can cause camera malfunctions or data loss. Back up your card and fully charge the battery first. Keep USB connected during card writes and service mode communication. **Never switch off the camera or remove the battery or card during a camera firmware update or recovery.**

Download the **Prismanta Studio** Windows x64 ZIP from [Releases](https://github.com/ZiyuZ/Prismanta/releases). Extract `prismanta-studio.exe` to a writable folder and run it. Studio includes Prismanta firmware for the G100D. See **Preferences → About** for third-party licenses. Select **Install & Manage** on the welcome screen or **Install** in the title bar.

- **New to Prismanta? Choose Try Prismanta (RAM).** Try film simulations and LUTs without rewriting the camera system. RAM activation ends when you remove the battery or the camera enters deep sleep after an extended period of inactivity. Your firmware and settings stay on the card.
- **Install (Persistent)** installs a loader on the camera. With the Prismanta card inserted, Prismanta loads automatically after battery changes. You can try RAM first and install the loader later.

Both methods require a **USB data cable**. A card reader can manage an existing installation or [prepare a Panasonic firmware update](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.md#stock).

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/wizard-en-dark.png" />
    <img src="docs/assets/wizard-en-light.png" alt="Wizard with RAM installation, persistent installation, card management, reactivation and stock recovery" width="800" />
  </picture>
</p>

[Connect the camera, enter service mode and finish setup](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.md#install)

In shooting mode, briefly press **Fn4** to open the menu with the default shortcut. If service mode communication is interrupted, follow the wizard to re-enter service mode.

## Camera controls

You can change the menu shortcut in Prismanta **Settings** on the camera or **Preferences** in Studio. Firmware updates preserve the camera’s shortcut by default. Choose **Film Simulation** or **LUT** and press **MENU/SET**.

- **The front dial changes the top tab without moving the yellow frame.** Press up/down to move the frame. Use the rear dial or left/right to change the highlighted option. When only one row is adjustable, either dial works. You can also tap the screen.
- **Settings → Controls → Open to** defaults to **Last position**. Reopening the menu restores the last page and highlighted row. Restarting the camera or reloading the firmware resets the menu to Home.
- In Film Simulation and LUT, press up to browse categories and down to return to the list.
- Hold **MENU/SET** on a film or LUT to add or remove a favorite. Press briefly to confirm. Look for the yellow bookmark and the **Favorites** category at the start of each list.
- Hold **Fn3** in the menu to see the current Photo Style without the Prismanta look. Release to return to your preview. In the simulator, hold **3**.
- Press **Fn1** to fine-tune the current look. For films with multiple scans, choose **Version** to switch between them. Press **MENU/SET** or half-press the shutter to apply and exit. Press **Back** to cancel the current change.
- Only one film simulation or LUT can be active at a time. Choose **No Film Simulation** or **No LUT** to turn it off.
- **Settings** starts on the middle row on your first visit. Press up to choose a tab or down to edit a value. Press **MENU/SET** to enter the next row. On the value row, press **MENU/SET** to apply and exit or **Back** to cancel. Press **DISP** to show or hide help for the selected item. Select **System → Reload firmware** to see the version.

Choose a ratio in **Picture → Aspect** to crop JPEGs to the guides. Select **Original** to keep the full image. Press **Fn1** to hide the menu and **MENU/SET** to apply. The date stamp stays inside the frame. Shoot RAW+JPEG to keep the full RAW.

[See framing and date stamp examples](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.md#picture)

## Manage the camera in Studio

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/studio-en-dark.png" />
    <img src="docs/assets/studio-en-light.png" alt="Studio home screen with a before-and-after slider, film simulations and Favorite LUTs" width="900" />
  </picture>
</p>

- **Films** — Search by name, brand or initials. Both `NC` and `CN` find Classic Neg.
- **Find LUTs** — Browse weekly and monthly LUMIX Lab charts for all looks, photos or videos in **Discover**. Filter by category in **LUMIX Lab** or filter by manufacturer and preview LUTs offline in **Looks**. Click the toolbar thumbnail to compare looks on the same photo.
- **Organize LUTs** — Click **+** to add a look to **My LUTs**, or import `.cube` files and ZIP archives there. Check the LUTs to sync, drag to reorder them and click the bookmark to add favorites. The G100D uses a 9³ grid, so results may differ from creator samples.

Connect the camera via USB and select **PC (Storage)**. When you reconnect the same card, Studio reads camera changes automatically if there are no pending edits in Studio. If both sides changed, the sync icon lights up. Click it to review the differences. Select **Use camera settings** to bring changes into Studio or **Write to camera** to apply Studio’s films, LUTs, favorites and preferences to the camera.

The camera library holds 1,024 entries. Each film scan and LUT uses one entry.

[LUMIX Lab charts, creator samples and automatic Photo Style switching](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.md#lut) · [Featured LUTs, defaults and resetting Studio](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.md#library)

## Updates and SD card management

Studio checks for updates at startup by default. You can also choose **Preferences → Check for updates**. The full package includes Studio and the matching Prismanta firmware. Save or sync edits before updating. Studio restarts automatically.

**Update the card** — Updating Studio leaves the SD card unchanged. Connect the camera and choose **Update now** when prompted, or open **Install → Update & manage SD card**.

1. Connect via USB and select **PC (Storage)**, or insert an existing Prismanta card into a reader, choose **Use card reader** and select the root of the card.
2. Check the drive and version, then select **Update and keep settings** or **Rewrite and keep settings** for the same version. Open **More actions** to disable or enable Prismanta, restore a backup or remove a staged package.
3. For USB, choose **Continue editing** to return to Studio or **Eject safely**. After editing, click the eject icon next to Sync. If changes are pending, choose **Sync and eject** or **Eject without syncing**. Disconnect USB and wait a moment in live view. If the firmware doesn't load automatically, open the Prismanta menu and select **Settings → System → Reload firmware**. For a reader, safely eject the card, insert it with the camera off and then switch on.

Under **Settings → System → Load new firmware**, choose **Live view** (the default) or **Menu open** to load updates automatically. You can also select **Notify only** or **Off**. Updates keep your existing preference.

[Download sources and verification](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.md#downloads) · [Reset settings and restore the default library](https://github.com/ZiyuZ/Prismanta/blob/main/docs/guide.md#reset)

## Uninstall

**RAM trial only? You do not need to restore stock firmware.** Safely eject the card, disconnect USB, turn the camera off and wait for the indicator to go out. Remove the battery to end the trial. Files stay on the card.

**Remove card files only** — Choose **Update & manage SD card → More actions → Remove firmware…**. Studio deletes the main program and moves the remaining resources and settings to a dated `PRISM-backup-` folder on the card. The persistent loader remains on the camera.

**Remove the persistent loader** — Choose **Install → Restore stock firmware (Uninstall)**. Fully charge the battery, insert a camera-formatted card, connect via USB and select **PC (Storage)**. Studio prepares the recovery file and archives any Prismanta library and settings on the card.

When prompted, disconnect USB, **switch the camera off and back on**, then press Playback ▶. Select **Yes** and press **MENU/SET**. After the automatic restart, leave the same card inserted, reconnect in **PC (Storage)** mode and choose **Remove restore files**. Studio verifies the card and recovery file before removal, keeping your photos and archive. If you choose **Clean up later**, remove `G100DV15.bin` from the card root after recovery to prevent another update prompt.

## Credits

Thanks to the [LUMIX Lab](https://www.panasonic.com/global/consumer/lumix/lumix-lab.html) creators. Studio credits each creator alongside their LUT and sample photos.

Thanks to João Almeida and the [t3mujinpack](https://github.com/t3mujinpack/t3mujinpack) contributors for sharing their film simulations under the [MIT license](third_party/t3mujinpack/LICENSE). Prismanta adapted their Fortia SP 50, ColorPlus 200 and Ektachrome 100 G color tables, among others, for the G100D. Additional film data comes from NOVA.

**GR series** — Thanks to [bastibe for the GR III color chart photos](https://github.com/bastibe/Darktable-Film-Simulation-Panel/tree/d6effd55cf37ce208c24cf8d072ac14028ca289b/styles_source). Prismanta fitted GR Positive to the Standard and Positive Film renderings of the same exposure. GR Negative uses the [ColorReps negative film LUT](https://colorreps.com/lut/ricoh-gr-negative-film). GR Hi-Contrast B&W uses a monochrome curve developed for Prismanta. All three are independent simulations.

Prismanta's own code is licensed under the [MIT License](LICENSE). NOVA components are subject to the [MIT license with the Commons Clause](third_party/nova/LICENSE). Fonts include Noto Sans SC and Barlow Condensed. Preview photos come from Unsplash and [Wikimedia Commons](https://github.com/ZiyuZ/Prismanta/blob/main/studio/assets/samples/CREDITS.md).

Special thanks to [frxncyyy/nova](https://github.com/frxncyyy/nova) for the original NOVA firmware and to [SodaPromise/nova-on-g100d](https://github.com/SodaPromise/nova-on-g100d) for bringing NOVA to the LUMIX G100D.
