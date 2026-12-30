<p align="right"><strong>English</strong> · <a href="README.zh-CN.md">简体中文</a></p>

<div align="center">

<h1 align="center">
  <img src="docs/assets/Prismanta-symbol.svg" width="96" alt="" /><br />
  Prismanta
</h1>

Third-party firmware for the Panasonic LUMIX G100D with film simulations and custom LUT support.

<p>
  <img src="docs/assets/badges/version.svg" alt="Version 0.5.1" />
  <img src="docs/assets/badges/target-g100d.svg" alt="LUMIX G100D" />
  <img src="docs/assets/badges/firmware-c11.svg" alt="Firmware · C11 + ARM Thumb-2" />
  <img src="docs/assets/badges/studio-mygo.svg" alt="Studio · Go + MyGo" />
  <img src="docs/assets/badges/license-mit.svg" alt="Prismanta code · MIT" />
</p>

**[Download](https://github.com/ZiyuZ/Prismanta/releases)**

</div>

<p align="center">
  <img src="docs/assets/g100d-en.gif" alt="The G100D simulator previews Velvia 50 and Fortia SP 50, then switches between the Daydream and Everything Golden Quick LUTs" width="720" /><br />
  <em>Simulator preview. Daydream switches to V-Log L and Everything Golden switches back to Standard. Results on the camera may vary.</em>
</p>

## First installation

> [!WARNING]
> Prismanta supports only the Panasonic LUMIX **DC-G100D** running stock firmware **V1.5 / MC3231**. Third-party firmware can cause camera malfunctions or data loss. Back up your card and fully charge the battery first. Keep USB connected during card writes and service mode communication. **Never switch off the camera or remove the battery or card during a camera firmware update or recovery.**

Download the **Prismanta Studio** Windows x64 ZIP from [Releases](https://github.com/ZiyuZ/Prismanta/releases). It includes Prismanta firmware for the G100D. Extract it to a writable folder, run `prismanta-studio.exe` and select **Install & Manage** on the welcome screen or **Install** in the title bar.

- **New to Prismanta? Choose Try Prismanta (RAM).** Try film simulations and LUTs without rewriting the camera system. RAM activation ends when you remove the battery or the camera enters deep sleep after an extended period of inactivity. Your firmware and settings stay on the card.
- **Install (Persistent)** installs a loader on the camera. With the Prismanta card inserted, Prismanta loads automatically after battery changes. You can try RAM first and install the loader later.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/wizard-en-dark.png" />
    <img src="docs/assets/wizard-en-light.png" alt="Wizard with RAM installation, persistent installation, card management, reactivation and stock recovery" width="800" />
  </picture>
</p>

Both methods require a **USB data cable**. A card reader can manage a card that already has Prismanta installed.

1. Insert the SD card in the camera and choose an installation method. Turn on the camera, connect it via USB, select **PC (Storage)** and press **MENU/SET**. Choose your settings or library in Studio.
2. For RAM installation, select **Write firmware and library**. For persistent installation, select **Next: Prepare firmware**. When needed, Studio downloads stock V1.5 from Panasonic, verifies it and prepares the files locally. Retry to resume an interrupted download, or select an original `G100DV15.zip` or `G100DV15.bin` file. Wait for safe ejection and leave USB connected.
3. In shooting mode, press **Fn4**. If **AEL** appears at the bottom left of the screen, continue to the next step. Otherwise, hold Fn4 for about two seconds and select **AF/AE LOCK**. If the settings don’t open, go to **Custom → Operation → Fn Button Set → Setting in REC mode** and assign Fn4 there.
4. Confirm the Fn4 setting in Studio. Switch off the camera, leaving the battery in place. Hold **Fn4 + WB + DISP** while switching on, then release the buttons. The shooting screen may still appear. Studio detects service mode automatically. If **Install driver** appears, read the [driver instructions](https://github.com/ZiyuZ/Prismanta/blob/main/docs/winusb.md).

<p align="center">
  <img src="docs/assets/g100d-buttons.png" alt="G100D rear view with Fn4 at the upper left and WB and DISP at the lower right" width="404" /><br />
  <em>Hold Fn4 + WB + DISP while switching on the camera to enter service mode.</em>
</p>

### Finish on the camera

- **RAM** — After **Activation complete**, unplug USB and restart normally. If Prismanta no longer loads, leave the Prismanta card inserted, choose **Reactivate (RAM)**, connect USB and enter service mode using the same buttons. This preserves the card contents.
- **Persistent** — When the wizard asks you to complete installation on the camera, **keep the camera on**, disconnect USB and press Playback ▶. At the firmware update prompt, press Left to select **Yes**, then **MENU/SET**. Wait for the camera to restart automatically. Prismanta removes the installer from the card on its first successful startup. If Studio detects an existing loader, follow its restart prompt instead.

In shooting mode, briefly press **Fn4** to open the menu with the default shortcut. If service mode communication is interrupted, follow the wizard to re-enter service mode.

## Camera controls

You can change the menu shortcut in Prismanta **Settings** on the camera or **Preferences** in Studio. Firmware updates preserve the camera’s shortcut by default. Choose **Film Simulation** or **LUT** and press **MENU/SET**.

- **The front dial changes the top tab without moving the yellow frame.** Press up/down to move the frame. Use the rear dial or left/right to change the highlighted option. When only one row is adjustable, either dial works. You can also tap the screen.
- **Settings → Startup → Open to** defaults to **Last position**. Reopening the menu restores the last page and highlighted row. Restarting the camera or reloading the firmware resets the menu to Home.
- In Film Simulation and LUT, press up to browse categories and down to return to the list.
- Press **Fn1** to fine-tune the current look. For films with multiple scans, choose **Version** to switch between them. Press **MENU/SET** or half-press the shutter to apply and exit. Press **Back** to cancel the current change.
- Only one film simulation or LUT can be active at a time. Choose **No Film Simulation** or **No LUT** to turn it off.
- **Settings** starts on the middle row on your first visit. Press up to choose a tab or down to edit a value. Press **MENU/SET** to enter the next row. On the value row, press **MENU/SET** to apply and exit or **Back** to cancel. Press **DISP** to show or hide help for the selected item. Open the **Firmware** tab to see the version.

### Aspect ratio and date stamp

Open **Picture** and turn the front dial to switch between **Aspect** and **Date stamp**. Press **Fn1** to hide the controls and **MENU/SET** to apply.

| 2.39:1 framing guide | Classic orange date stamp · Medium |
| --- | --- |
| <img src="docs/assets/aspect-guide.png" alt="Mountain peaks framed by thin lines and amber corners" width="440" /> | <img src="docs/assets/date-stamp.png" alt="Beach sunset with an orange date in the bottom right" width="440" /> |

- **Aspect** — A thin outline and amber corners mark the selected ratio. The scene outside the frame stays visible in live view. On the JPEG, this area turns black by default. Choose white under **JPEG bar color**, or select **Original** to keep the full image.
- **Date stamp** — Choose Classic orange, Soft red or Warm yellow, then set the font, date format, size (Small, Medium or Large) and corner. The stamp uses the camera clock and appears only on the JPEG.

The preview assumes a 4:3 source until the camera processes a photo and adjusts to its actual aspect ratio. **JPEG dimensions stay the same. Black or white bars overwrite the edges of the photo.** Shoot RAW+JPEG to keep the full image.

## Manage the camera in Studio

Connect the camera via USB and select **PC (Storage)**. If camera settings have changed since the last sync, the sync icon in the title bar lights up. Click it to review the differences. Select **Use camera settings** to bring changes into Studio or **Write to camera** to apply Studio’s films, Quick LUTs and preferences to the camera.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/studio-en-dark.png" />
    <img src="docs/assets/studio-en-light.png" alt="Studio home screen with a before-and-after slider, film simulations and Quick LUTs" width="900" />
  </picture>
</p>

Studio includes 101 film simulations with 47 selected by default. In **Films**, search by name, initials or brand. Try `NC` (the canister label) or `CN` (the initials) to find Classic Neg, or combine terms like `Kodak 400`.

The camera library holds 1,024 entries. Each film scan and LUT uses one entry. All bundled films and LUTs together use 524. If your card exceeds the limit, reduce the selection and sync with Studio v0.4.1 before upgrading.

**GR Positive** now uses measurements from a Ricoh GR III color chart to reduce false contours in out-of-focus backgrounds. If your card has the previous version, open **Sync with camera**, review **Film table · GR Positive** and select **Write to camera**. No firmware reinstall is needed.

**Fortia SP 50** is a featured film for blossoms and blue skies. Both this third-party simulation and [FORTE CHROME](https://www.fujifilm-x.com/global/products/film-simulation/forte-chrome/) on the Fujifilm X-T6 draw on Fortia SP slide film. Results will differ from Fujifilm's in-camera mode. Try **ColorPlus 200** for warmer everyday scenes or **Kodak E100G** for natural skin tones.

### Find and organize LUTs

Prismanta groups LUTs by subject or look on both the camera and in Studio. Everyday, Portrait, Landscape, Night, Cinematic, Creative and Monochrome are independent of the input Photo Style. To compare LUTs on the same photo, click the photo thumbnail in the toolbar to choose a built-in sample or select **Open photo** to use your own. Your selection also applies to the home screen and film simulations.

**LUTs** opens on **Discover**, with six official LUMIX Lab charts. Browse weekly and monthly rankings for all LUTs, photos or video. Choose Global, Asia, Americas or Europe in the upper right. Each chart shows the top five. Select its title or **View all** to see the top 50, search within the chart or add the results in bulk. Filtering preserves official ranks. The numbers beside the download icons are lifetime totals.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/discover-en-dark.webp" />
    <img src="docs/assets/discover-en-light.webp" alt="LUMIX Lab weekly and monthly charts for all LUTs, photos and video" width="900" />
  </picture>
</p>

When you open **Discover**, Studio refreshes charts older than six hours. Use the refresh button to update charts and download counts manually. Offline, Studio shows the last saved charts or the built-in snapshot.

Switch to **All LUTs** to compare looks on one photo, filter by category and sort by name or downloads. **Discover** and **All LUTs** keep separate searches and share the **Auto-switch only** filter.

Open a LUT to see its base Photo Style and creator notes offline in English or Chinese. Select **Creator sample** in the photo picker to download and cache the original and graded photos. **Auto photo** uses the creator’s cached original when available and otherwise picks a built-in photo for the LUT. **Discover** compares the creator’s original and graded photos. **My LUTs** previews your edits on the original.

Enable **Auto-switch only** to limit results to LUTs with automatic Photo Style switching. In **My LUTs**, choose a **Photo Style** for each LUT and sync to apply. **Approx.** indicates a similar style. **Unassigned** leaves the current camera style in place until you choose one.

**Experimental V-Log L auto-switching** is available for VLOG-tagged LUTs with Photo Style set to **Default**. The firmware tries to select V-Log L, preserves custom styles already based on Log and restores the original style when the LUT is disabled. Changes wait until recording stops. For the first test, set ISO to 400 or higher and check the style, exposure and video luminance range before shooting. Automatic ISO and luminance range adjustments still need hardware verification. To control the style manually, select **Keep current style** in **My LUTs**. Without native Log, the firmware approximates log input for LUTs that require it.

Click **+** to add a look to **My LUTs**, or import `.cube` files and ZIP archives there. Check the LUTs to sync, drag to reorder them and pin favorites to Quick. The G100D uses a 9³ grid, so results may differ from creator samples.

**Featured** takes the first 37 LUTs that support automatic Photo Style switching from the global weekly LUMIX Lab chart included in this release. The first six are shortcuts. Daydream and Sunset Hour use V-Log L. Refreshing **Discover** leaves the preset and your selection unchanged.

To apply this set to an existing installation, go to **Preferences → Library**, select **Featured** next to **LUTs to sync**, then sync with the camera. Studio keeps your other LUTs and edits.

**Preferences → Restore library and preferences** resets films, LUTs and camera preferences in Studio, removing added and imported entries. Your original files stay intact. The camera changes only after you sync.

To start over, choose **Preferences → Clear local settings**. After confirmation, Studio clears import and sync history, discards unsynced changes, resets all preferences and returns to Welcome. If a damaged configuration prevents startup, run `prismanta-studio.exe --reset`. To try the defaults temporarily, use `prismanta-studio.exe --fresh`.

## Updates and SD card management

Studio checks for updates at startup by default. You can also choose **Preferences → Check for updates**. The full package includes Studio and the matching Prismanta firmware. Save or sync edits before updating. Studio restarts automatically.

**Download source** — In **Preferences → Download source**, choose **Auto**, **GitHub only**, **Mirror first** or **Custom**. Auto starts with GitHub and falls back to the third-party [GH-Proxy](https://gh-proxy.com/docs/github-accelerator) service (`gh-proxy.org`) on connection issues. It prefers the last successful automatic route for 24 hours. Mirror first and Custom fall back to GitHub. A custom HTTPS prefix must accept the full GitHub download URL after it. Interrupted downloads can resume when the server supports it.

Mirrors serve only Prismanta update packages. Studio still needs access to the GitHub API to check versions and obtain SHA-256 digests. It discards mismatched downloads. Panasonic firmware downloads are separate.

**Update the card** — Updating Studio leaves the SD card unchanged. Connect the camera and choose **Update now** when prompted, or open **Install → Update & manage SD card**.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/card-en-dark.png" />
    <img src="docs/assets/card-en-light.png" alt="Updating from 0.2.2 to 0.3.0 with separate controls to keep or reset settings" width="900" />
  </picture>
</p>

1. Connect via USB and select **PC (Storage)**, or insert an existing Prismanta card into a reader, choose **Use card reader** and select the root of the card.
2. Check the drive and version, then select **Update and keep settings** or **Rewrite and keep settings** for the same version. Open **More actions** to disable or enable Prismanta, restore a backup or remove a staged package.
3. For USB, disconnect when prompted and wait a moment in live view. If the firmware doesn't load automatically, open the Prismanta menu and select **Settings → Firmware → Reload firmware**. For a reader, safely eject the card, insert it with the camera off and then switch on.

Under **Settings → Firmware → Load new firmware**, choose **Live view** (the default) or **Menu open** to load updates automatically. You can also select **Notify only** or **Off**. Updates keep your existing preference.

To reset your settings during an update or reinstall, select **Update and reset settings…** or **Rewrite and reset settings…**, then confirm with **Reset and write**. Studio and the camera will use the featured films, LUTs and default camera preferences bundled with this version of Studio. The menu language follows Studio and the shortcut returns to a short press of Fn4. Added LUTs and unsynced edits are removed from Studio. Photos and source files are kept. After safe ejection, disconnect and restart the camera before opening the menu so the previous firmware cannot save outdated settings.

## Uninstall

**Remove the persistent loader** — Choose **Install → Restore stock firmware (Uninstall)**. Fully charge the battery, insert a camera-formatted card, connect via USB and select **PC (Storage)**. Studio prepares the recovery file and archives any Prismanta library and settings on the card.

When prompted, disconnect USB, **switch the camera off and back on**, then press Playback ▶. Select **Yes** and press **MENU/SET**. After the automatic restart, leave the same card inserted, reconnect in **PC (Storage)** mode and choose **Remove restore files**. Studio verifies the card and recovery file before removal, keeping your photos and archive. If you choose **Clean up later**, remove `G100DV15.bin` from the card root after recovery to prevent another update prompt.

**Clear RAM activation** — After safe ejection, unplug USB, switch off the camera and wait for the indicator to go out. Remove and reinsert the battery.

**Remove card files only** — Choose **Update & manage SD card → More actions → Remove firmware…**. Studio deletes the main program and moves the remaining resources and settings to a dated `PRISM-backup-` folder on the card. The persistent loader remains on the camera.

## Credits

Thanks to the [LUMIX Lab](https://www.panasonic.com/global/consumer/lumix/lumix-lab.html) creators. Studio credits each creator alongside their LUT and sample photos.

Thanks to João Almeida and the [t3mujinpack](https://github.com/t3mujinpack/t3mujinpack) contributors for sharing their film simulations under the [MIT license](third_party/t3mujinpack/LICENSE). Prismanta adapted their Fortia SP 50, ColorPlus 200 and Ektachrome 100 G color tables, among others, for the G100D. Additional film data comes from NOVA.

**GR series** — Thanks to [bastibe for the GR III color chart photos](https://github.com/bastibe/Darktable-Film-Simulation-Panel/tree/d6effd55cf37ce208c24cf8d072ac14028ca289b/styles_source). Prismanta fitted GR Positive to the Standard and Positive Film renderings of the same exposure. GR Negative uses the [ColorReps negative film LUT](https://colorreps.com/lut/ricoh-gr-negative-film). GR Hi-Contrast B&W uses a monochrome curve developed for Prismanta. All three are independent simulations.

Prismanta's own code is licensed under the [MIT License](LICENSE). NOVA components are subject to the [MIT license with the Commons Clause](third_party/nova/LICENSE). Fonts include Noto Sans SC and Barlow Condensed. Preview photos come from Unsplash and [Wikimedia Commons](https://github.com/ZiyuZ/Prismanta/blob/main/studio/assets/samples/CREDITS.md).

Special thanks to [frxncyyy/nova](https://github.com/frxncyyy/nova) for the original NOVA firmware and to [SodaPromise/nova-on-g100d](https://github.com/SodaPromise/nova-on-g100d) for bringing NOVA to the LUMIX G100D.
