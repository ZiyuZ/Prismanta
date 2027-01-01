# Prismanta user guide

[Back to README](../README.md) · [简体中文](guide.zh-CN.md)

> [!WARNING]
> Prismanta supports only the Panasonic LUMIX **DC-G100D** running stock firmware **V1.5 / MC3231**. Third-party firmware can cause camera malfunctions or data loss. Back up your card and fully charge the battery first. Keep USB connected during card writes and service mode communication. **Never switch off the camera or remove the battery or card during a camera firmware update or recovery.**

<a id="stock"></a>

## Check or update Panasonic firmware

On the DC-G100D, open **MENU/SET → Setup (wrench) → Version Disp.** and check the body version. If it is V1.5, proceed to Prismanta setup. Do not downgrade a newer version.

For older versions, open **Install & Manage → Check or update Panasonic firmware**. Download the [Panasonic update](https://av.jpn.support.panasonic.com/support/global/cs/dsc/download/fts/dl/g100d.html) or select the original `G100DV15.zip` or `G100DV15.bin`. Connect a card formatted in this camera via USB or a card reader. Check the drive before writing. This only copies the Panasonic update.

Safely eject and disconnect USB. Insert the card with the camera off. Turn it on, press Playback and confirm the update to V1.5. Wait for the update and restart, check the body version, then follow the wizard to remove the update file. Return to **Install & Manage** to try or install Prismanta.

<a id="install"></a>

## Connect the camera, enter service mode and finish setup

Download the **Prismanta Studio** Windows x64 ZIP from [Releases](https://github.com/ZiyuZ/Prismanta/releases). It includes Prismanta firmware for the G100D. Extract it to a writable folder, run `prismanta-studio.exe` and select **Install & Manage** on the welcome screen or **Install** in the title bar.

- **New to Prismanta? Choose Try Prismanta (RAM).** Try film simulations and LUTs without rewriting the camera system. RAM activation ends when you remove the battery or the camera enters deep sleep after an extended period of inactivity. Your firmware and settings stay on the card.
- **Install (Persistent)** installs a loader on the camera. With the Prismanta card inserted, Prismanta loads automatically after battery changes. You can try RAM first and install the loader later.

Both RAM and persistent installation require a **USB data cable**.

1. Insert the SD card in the camera and choose an installation method. Turn on the camera, connect it via USB, select **PC (Storage)** and press **MENU/SET**. Choose your settings or library in Studio.
2. For RAM installation, select **Write firmware and library**. For persistent installation, select **Next: Prepare firmware**. When needed, Studio downloads stock V1.5 from Panasonic, verifies it and prepares the files locally. Retry to resume an interrupted download, or select an original `G100DV15.zip` or `G100DV15.bin` file. Wait for safe ejection and leave USB connected.
3. In shooting mode, press **Fn4**. If **AEL** appears at the bottom left of the screen, continue to the next step. Otherwise, hold Fn4 for about two seconds and select **AF/AE LOCK**. If the settings don’t open, go to **Custom → Operation → Fn Button Set → Setting in REC mode** and assign Fn4 there.
4. Confirm the Fn4 setting in Studio. Switch off the camera, leaving the battery in place. Hold **Fn4 + WB + DISP** while switching on, then release the buttons. The shooting screen may still appear. Studio detects service mode automatically. If **Install driver** appears, read the [driver instructions](https://github.com/ZiyuZ/Prismanta/blob/main/docs/winusb.md).

<p align="center">
  <img src="assets/g100d-buttons.png" alt="G100D rear view with Fn4 at the upper left and WB and DISP at the lower right" width="404" /><br />
  <em>Hold Fn4 + WB + DISP while switching on the camera to enter service mode.</em>
</p>

### Finish on the camera

- **RAM** — After **Activation complete**, unplug USB and restart normally. If Prismanta no longer loads, leave the Prismanta card inserted, choose **Reactivate (RAM)**, connect USB and enter service mode using the same buttons. This preserves the card contents.
- **Persistent** — When the wizard asks you to complete installation on the camera, **keep the camera on**, disconnect USB and press Playback ▶. At the firmware update prompt, press Left to select **Yes**, then **MENU/SET**. Wait for the camera to restart automatically. Prismanta removes the installer from the card on its first successful startup. If Studio detects an existing loader, follow its restart prompt instead.

<a id="picture"></a>

## See framing and date stamp examples

| 2.39:1 framing guide | Classic orange date stamp · Medium |
| --- | --- |
| <img src="assets/aspect-guide.png" alt="Mountain peaks framed by thin lines and amber corners" width="440" /> | <img src="assets/date-stamp.png" alt="Beach sunset with an orange date in the bottom right" width="440" /> |

- **Aspect** — A thin outline and amber corners mark the selected ratio. The scene outside the frame stays visible in live view. The camera crops the JPEG to the guides. Encoder alignment can shift the final ratio slightly. Select **Original** to keep the full image.
- **Date stamp** — Choose Classic orange, Soft red or Warm yellow, then set the font, date format, size (Small, Medium or Large) and corner. The stamp uses the camera clock and appears only on the JPEG.

<a id="lut"></a>

## LUMIX Lab charts, creator samples and automatic Photo Style switching

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/discover-en-dark.webp" />
    <img src="assets/discover-en-light.webp" alt="LUMIX Lab weekly and monthly charts for all LUTs, photos and video" width="900" />
  </picture>
</p>

Click Refresh in **Discover** to update the charts for the selected region and download counts. In **LUMIX Lab**, Refresh updates only download counts. Studio stores the results and update times locally. Opening a page or switching regions uses the saved or built-in data.

Open a LUT to see its base Photo Style and creator notes offline in English or Chinese. Select **Creator sample** in the photo picker to download and cache the original and graded photos. **Auto photo** uses the creator’s cached original when available and otherwise picks a built-in photo for the LUT. **Discover** compares the creator’s original and graded photos. **My LUTs** previews your edits on the original.

**Looks** includes 26 offline LUTs. Filter by manufacturer, open a thumbnail to compare with the original, or click + to add a look to **My LUTs**. The bulk action adds only missing looks from the current selection. After syncing, select **Cinematic** in the camera LUT menu. Leave Photo Style on **Default** for V-Log L.

Select **Random photos** to shuffle the 15 samples. To compare looks on one image, select a thumbnail in the photo picker, open a local photo or choose **Use this photo** in the detail view.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/cinema-en-dark.webp" />
    <img src="assets/cinema-en-light.webp" alt="The Looks tab with manufacturer filters and sample photos" width="900" />
  </picture>
</p>

The [ARRI LogC3](https://www.arri.com/en/software/postproduction-software/legacy/lut-generator) and [ARRI Look Library](https://www.arri.com/en/learn/image-science/arri-look-files) Rec.709 transforms assume V-Gamut and LogC3 EI 800. [Panasonic VariCam](https://pro-av.panasonic.net/en/products/cinema_cameras/previous_models/lut/) looks use the V-Log E-E versions.

[Leica](https://leica-camera.com/en-US/photography/cameras/sl/sl3-black/downloads) uses L-Log / BT.2020 and [Sony Cine](https://sony-cinematography.com/resources/luts/) uses S-Log3 / S-Gamut3.Cine. The Hasselblad filter includes DJI’s [Mavic 3 Vivid](https://www.dji.com/downloads/softwares/transcoding-mavic-3) and [Mavic 4 Pro standard and Vivid](https://www.dji.com/lut) looks for Hasselblad cameras (D-Log / D-Gamut). These do not reproduce X System HNCS. These LUTs are adapted for V-Log L. Studio previews are approximate.

**Updating LUTs** — In **Update & manage SD card**, choose **Update and keep settings**. The wizard updates older built-in LUTs on the card and keeps their order, favorites and adjustments. Custom LUTs are unchanged. To apply the new conversion to a custom LUT, import the original `.cube` file again.

Enable **Auto-switch only** to limit results to LUTs with automatic Photo Style switching. In **My LUTs**, choose a **Photo Style** for each LUT and sync to apply. **Approx.** indicates a similar style. **Unassigned** leaves the current camera style in place until you choose one.

**Experimental V-Log L auto-switching** is available for VLOG-tagged LUTs with Photo Style set to **Default**. The firmware tries to select V-Log L, preserves custom styles already based on Log and restores the original style when the LUT is disabled. Changes wait until recording stops. For the first test, set ISO to 400 or higher and check the style, exposure and video luminance range before shooting. Automatic ISO and luminance range adjustments still need hardware verification. To control the style manually, select **Keep current style** in **My LUTs**. Without native Log, the firmware approximates log input for LUTs that require it.

<a id="library"></a>

## Featured LUTs, defaults and resetting Studio

Choose **Featured + favorites** in **Preferences → Library**, then sync. Studio keeps your favorite films and LUTs, existing order and adjustments. Use **Restore picks** in the favorites row to replace your favorites with the recommended ones.

**Reset** on an individual film or LUT turns off JPEG grain, diffusion and halation after syncing. Choose **Keep** for any effect you want to leave unchanged on the camera.

**Preferences → Restore library and preferences** resets films, LUTs and camera preferences in Studio, removing added and imported entries. Your original files stay intact. The camera changes only after you sync.

To start over, choose **Preferences → Clear local settings**. After confirmation, Studio clears import and sync history, discards unsynced changes, resets all preferences and returns to Welcome. If a damaged configuration prevents startup, run `prismanta-studio.exe --reset`. To try the defaults temporarily, use `prismanta-studio.exe --fresh`.

## Favorites, sync and eject

Use matching versions of Studio and the Prismanta camera firmware. Older versions can clear film favorites when saving. After updating Studio, choose **Update & manage SD card → Update and keep settings**.

Select a film or LUT, then hold MENU/SET or tap the favorite action in the bottom bar. Press briefly to confirm or press Back to cancel. Removing a favorite hides the bookmark immediately. Confirm the change and reopen the menu to refresh the Favorites list.

Studio starts with six favorite films and six favorite LUTs. You can remove them all. To bring back the recommendations, go to **Preferences → Library** and choose **Restore picks** on the corresponding row. Only items selected for sync can be added to favorites.

The Studio home page shows favorites first, or selected items if there are no favorites. Click a thumbnail to preview it or a section heading to manage the library.

Reconnect the same card to load camera settings automatically when Studio has no pending changes. If both sides changed, select Sync to compare. After updating the firmware, choose **Continue editing** to stay connected. When finished, click the eject icon in the title bar. If prompted, choose **Sync and eject** or **Eject without syncing**. Wait for confirmation before unplugging USB.

<a id="downloads"></a>

## Download sources and verification

**Download source** — In **Preferences → Download source**, choose **Auto**, **GitHub only**, **Mirror first** or **Custom**. Auto starts with GitHub and falls back to the third-party [GH-Proxy](https://gh-proxy.com/docs/github-accelerator) service (`gh-proxy.org`) on connection issues. It prefers the last successful automatic route for 24 hours. Mirror first and Custom fall back to GitHub. A custom HTTPS prefix must accept the full GitHub download URL after it. Interrupted downloads can resume when the server supports it.

Mirrors serve only Prismanta update packages. Studio still needs access to the GitHub API to check versions and obtain SHA-256 digests. It discards mismatched downloads. Panasonic firmware downloads are separate.

<a id="reset"></a>

## Reset settings and restore the default library

To reset your settings during an update or reinstall, select **Update and reset settings…** or **Rewrite and reset settings…**, then confirm with **Reset and write**. Studio and the camera will use the featured films, LUTs and default camera preferences bundled with this version of Studio. The menu language follows Studio and the shortcut returns to a short press of Fn4. Added LUTs and unsynced edits are removed from Studio. Photos and source files are kept. After safe ejection, disconnect and restart the camera before opening the menu so the previous firmware cannot save outdated settings.
