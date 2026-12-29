<p align="right"><strong>English</strong> · <a href="README.zh-CN.md">简体中文</a></p>

<div align="center">

<h1 align="center">
  <img src="docs/assets/Prismanta-symbol.svg" width="96" alt="" /><br />
  Prismanta
</h1>

Third-party firmware for the Panasonic LUMIX G100D with film simulations and custom LUT support.

<p>
  <img src="docs/assets/badges/status-beta.svg" alt="Status: Beta" />
  <img src="docs/assets/badges/target-g100d.svg" alt="LUMIX G100D" />
  <img src="docs/assets/badges/firmware-c11.svg" alt="Firmware · C11 + ARM Thumb-2" />
  <img src="docs/assets/badges/studio-mygo.svg" alt="Studio · Go + MyGo" />
  <img src="docs/assets/badges/license-mit.svg" alt="Prismanta code · MIT" />
</p>

**[Download](https://github.com/ZiyuZ/Prismanta/releases)**

</div>

<p align="center">
  <img src="docs/assets/g100d-en.gif" alt="The G100D simulator cycles through color and monochrome films, then switches Photo Style for the Ontario and Everything Golden LUTs" width="720" /><br />
  <em>Film simulations and Quick LUTs in the simulator. The camera display and final image may differ.</em>
</p>

> [!NOTE]
> Prismanta is still in development and currently supports only temporary activation. If Prismanta does not load at power-on, leave the SD card with Prismanta in the camera and choose **Install → Reactivate** in Studio. This restores the startup hook in RAM and preserves the firmware and settings on the card.

## First installation

> [!WARNING]
> Prismanta supports only the Panasonic LUMIX **DC-G100D** running stock firmware **V1.5 / MC3231**.
>
> Third-party firmware may cause camera malfunctions or loss of data on the SD card. Before installing or updating, back up the card and charge the battery. Keep the camera on and USB connected during writes and activation.

You'll need a Windows x64 PC and a USB data cable. For a first installation, start the camera in service mode and restart normally after activation.

1. Download the **Prismanta Studio** Windows x64 ZIP from [Releases](https://github.com/ZiyuZ/Prismanta/releases). It includes the Prismanta firmware. Extract the entire ZIP to a writable folder, run `prismanta-studio.exe` and choose **Install Prismanta**.
2. Connect the camera via USB and select **PC (Storage)** on the camera. Check the model and version. If you're using a new card, choose which films and LUTs to install. Click **Write firmware and library**. Wait for Studio to confirm safe ejection. The USB cable can stay connected.
3. In shooting mode, press **Fn4**. If **AEL** appears at the bottom left of the screen, continue to the next step. Otherwise, hold Fn4 for about two seconds and select **AF/AE LOCK**. If the settings don’t open, go to **Custom → Operation → Fn Button Set → Setting in REC mode** and assign Fn4 there.
4. Select **Confirm and activate**. Switch the camera off and leave the battery in place. Hold **Fn4 + WB + DISP** while switching it on, then release the buttons. The normal shooting screen may still appear. Studio detects service mode and starts activation automatically. If **Install driver** appears, review the [driver instructions](https://github.com/ZiyuZ/Prismanta/blob/main/docs/winusb.md) and approve the Windows prompt.
5. When the wizard reports that installation is complete, unplug USB and switch the camera off and back on normally. Look for **Prismanta loaded**, then briefly press **Fn4** to open the menu.

<p align="center">
  <img src="docs/assets/g100d-buttons.png" alt="G100D rear view with Fn4 at the upper left and WB and DISP at the lower right" width="404" /><br />
  <em>Hold Fn4 + WB + DISP while switching on the camera to enter service mode.</em>
</p>

If activation is interrupted, follow the wizard to re-enter service mode. Studio checks the camera’s progress before resuming.

## Camera controls

You can change the menu shortcut in Prismanta **Settings** on the camera or **Preferences** in Studio. Firmware updates preserve the camera’s shortcut by default. Choose **Film Simulation** or **LUT** and press **MENU/SET**.

- Use the **front dial** or up/down to switch categories and the **rear dial** or left/right to choose a look.
- Press **Fn1** to fine-tune the current look. For films with multiple scans, choose **Version** to switch between them. Press **MENU/SET** or half-press the shutter to apply and exit. Press **Back** to cancel the current change.
- Only one film simulation or LUT can be active at a time. Choose **No Film Simulation** or **No LUT** to turn it off.
- In **Settings**, the **front dial switches tabs** and the **rear dial selects an item** within the current tab by default. Up and down step through items across tabs. To change a value, use left/right, tap the screen or hold **MENU/SET** and turn the rear dial. Release the button to keep editing. Press **MENU/SET** separately to apply or **Back** to cancel. Press **DISP** for help and the firmware version.

## Manage the camera in Studio

Connect the camera via USB and select **PC (Storage)**. If camera settings have changed since the last sync, the sync icon in the title bar lights up. Click it to review the differences. Select **Use camera settings** to bring changes into Studio or **Write to camera** to apply Studio’s films, Quick LUTs and preferences to the camera.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/studio-en-dark.png" />
    <img src="docs/assets/studio-en-light.png" alt="Studio home screen with a before-and-after slider, film simulations and Quick LUTs" width="900" />
  </picture>
</p>

### Find and organize LUTs

Prismanta groups LUTs by subject or look on both the camera and in Studio. Everyday, Portrait, Landscape, Night, Cinematic, Creative and Monochrome are independent of the input Photo Style. To compare LUTs on the same photo, click the photo thumbnail in the toolbar to choose a built-in sample or select **Open photo** to use your own. Your selection also applies to the home screen and film simulations.

Open a LUT to see its base Photo Style and creator notes offline in English or Chinese. Select **Creator sample** in the photo picker to download and cache the original and graded photos. **Auto photo** uses the creator’s cached original when available and otherwise picks a built-in photo for the LUT. **Discover** compares the creator’s original and graded photos. **My LUTs** previews your edits on the original.

Clear **Auto-switch only** to see the full collection. In **My LUTs**, choose a **Photo Style** for each LUT and sync to apply. **Approx.** indicates a similar style. **Unassigned** leaves the current camera style in place until you choose one.

Select V-Log L or Custom on the camera. V-Log L requires at least ISO 400. When V-Log L is off, the firmware approximates log input for LUTs that require it.

Click **+** to add a look to **My LUTs**, or import `.cube` files and ZIP archives there. Check the LUTs to sync, drag to reorder them and pin favorites to Quick. The G100D uses a 9³ grid, so results may differ from creator samples.

To switch back to the featured set, go to **Preferences → Library** and select **Featured** next to **LUTs to sync**. Studio keeps your other LUTs and edits.

**Preferences → Restore library and preferences** resets films, LUTs and camera preferences in Studio, removing added and imported entries. Your original files stay intact. The camera changes only after you sync.

To start over, choose **Preferences → Clear local settings**. After confirmation, Studio clears import and sync history, discards unsynced changes, resets all preferences and returns to Welcome. If a damaged configuration prevents startup, run `prismanta-studio.exe --reset`. To try the defaults temporarily, use `prismanta-studio.exe --fresh`.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/discover-en-dark.webp" />
    <img src="docs/assets/discover-en-light.webp" alt="Discover previews different LUTs on coastal scenes, sunsets and portraits" width="900" />
  </picture>
</p>

## Updates

By default, Studio checks for firmware and app updates at startup. You can also select **Check for updates** in **Preferences**.

- **Prismanta firmware** — Connect the camera in **PC (Storage)** mode. Select the new **Prismanta** version, then choose **Write firmware** to keep your settings. After safe ejection, disconnect USB and open the Prismanta menu. If update checks are off, select **Reload** in the camera’s Prismanta settings.
- **Studio** — Save or sync your changes. Select the new **Studio** version. Studio restarts after the update.

When updating or reinstalling the same version, choose **Restore latest defaults**, then **Write firmware and restore defaults**. Studio and the camera will use the featured films, LUTs and default camera preferences bundled with this version of Studio. The menu language follows Studio and the shortcut returns to a short press of Fn4. Added LUTs and unsynced edits are removed from Studio. Photos and source files are kept.

## Uninstall

To remove the firmware from the SD card, connect the camera in **PC (Storage)** mode. Open Studio’s installation wizard and select **Remove firmware…** on the review screen. After confirmation, Studio deletes the active firmware and keeps the rest of `PRISM` in a dated `PRISM-backup-` folder on the card. Photos and local settings are preserved. You can choose a new library on the next installation.

To clear only the temporary activation, skip the previous step. After safe ejection, disconnect USB and switch the camera off. Wait for the indicator to go out, then **remove and reinsert the battery**.

## Credits

Thanks to the [LUMIX Lab](https://www.panasonic.com/global/consumer/lumix/lumix-lab.html) creators. Studio credits each creator alongside their LUT and sample photos.

Prismanta's own code is licensed under the [MIT License](LICENSE). Film data draws on t3mujinpack and NOVA. Thanks to ColorReps for the [GR Positive](https://colorreps.com/lut/ricoh-gr-positive-film) and [GR Negative](https://colorreps.com/lut/ricoh-gr-negative-film) LUTs, adapted to the G100D color grid. GR Hi-Contrast B&W uses a separate monochrome curve developed for Prismanta. NOVA components are subject to the [MIT license with the Commons Clause](third_party/nova/LICENSE). Fonts include Noto Sans SC and Barlow Condensed. Preview photos come from Unsplash and [Wikimedia Commons](https://github.com/ZiyuZ/Prismanta/blob/main/studio/assets/samples/CREDITS.md).

Special thanks to [frxncyyy/nova](https://github.com/frxncyyy/nova) for the original NOVA firmware and to [SodaPromise/nova-on-g100d](https://github.com/SodaPromise/nova-on-g100d) for bringing NOVA to the LUMIX G100D.
