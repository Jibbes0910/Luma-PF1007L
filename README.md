# Luma for the PF1007L

A standalone touchscreen photo frame that boots Linux from a microSD card. Pick albums, pair portraits, set a night schedule and invite someone on your Wi-Fi to add pictures with a QR code. Everyday playback works offline. No companion computer or AiMOR account is needed.

![Luma slideshow controls over a synthetic coastal landscape](docs/demo-player-controls.png)

| Home | Albums |
| --- | --- |
| ![Home menu](docs/demo-menu.png) | ![Album picker](docs/demo-gallery-albums.png) |
| ![Light settings](docs/demo-display-light.png) | ![Rotation and touch settings](docs/demo-display-setup.png) |

All screenshots use generated sample scenes. [View a smart pair](docs/demo-player-pair.png).

## Is this your frame?

This project targets **PF1007L hardware with an Allwinner A33, 1 GB RAM, 800 × 1280 DSI panel, Silead GSL touch and AIC8800DC Wi-Fi**. AiMOR is also used on other devices. A similar case or a PF1007 label alone is insufficient. Verify the board and touch module before building. See [hardware and recovery](docs/hardware.md).

The build uses a removable-card bootloader configuration with the internal eMMC slot excluded. The build checks that the Linux device tree disables eMMC. Power off and remove the card to return to the original Android boot path on the tested hardware. Keep a backup of anything important.

## Before you start on AiMOR

**To use the wizard’s ADB option, you must set ADB to “Is Open” in the AiMOR test app.** This guide intentionally omits the steps for accessing the test app.

Confirm your own computer is authorized with `adb devices`. The wizard reads the touchscreen module. It does not automatically request root. Some firmware versions restrict this read. See [ADB access and backup options](docs/hardware.md) before proceeding. If you have the matching firmware or a suitable backup already, you can build without connecting to Android.

## Make your own card

You will need a spare microSD card, card reader, original wall supply, and a computer with Python 3.10+, Git, curl, shasum, Bash, OpenSSH and Docker with ARMv7 emulation. The build was developed on macOS. Allow about 20 GB of working space plus the selected image size. Use a normal user account.

1. Get your own touchscreen firmware. The wizard accepts a local Android boot image, uncompressed raw backup, gslX680new.ko module or matching gsl_m86_hd.fw file. If your frame already allows authorized Android debugging, you can also try the wizard’s adb option. [How to identify and obtain the input](docs/hardware.md).
2. Download this repository as a ZIP and unpack it, or clone it. Open a terminal in the project directory and run the wizard.

```sh
python3 setup.py
```

3. Confirm the model. Enter the firmware path without quotes. Choose the **image size in MiB**. The default 7168 fits a typical 8 GB card. For a 32 GB card, 28672 leaves room for capacity differences. Space beyond the image remains unused. Enter your IANA time zone, for example Europe/Berlin or America/New_York.
4. Leave the Wi-Fi name empty for an offline frame. Otherwise choose a trusted 2.4 GHz WPA2 network. SSH and weather are optional. Weather uses city coordinates and makes requests from the frame itself. The first build downloads and compiles system components.
5. The wizard prints a private build directory under your home folder. Open its images folder. Select Luma-PF1007L.img in a disk image writer such as balenaEtcher. **Writing an image erases the entire target.** Disconnect other removable drives, verify the spare card’s capacity and name, flash and verify it. The wizard itself never writes a physical disk. Decline any prompt to initialize or format the card.
6. Reinsert the card in the reader. Inside FRAMEPICS/Photos, create one folder per album and add JPEG or PNG stills. Eject both volumes. With the frame off, insert the card and start it on wall power.

**Keep the private build folder and card private.** They include your firmware and may include a usable Wi-Fi key, SSH identity and location. Never upload them to an issue or release. No ready-to-flash image is included.

## Use Luma

- Tap for controls, hold for the main menu, swipe left or right to browse, swipe down for quick settings, or pinch to zoom.
- Under **Slideshow**, choose one or more albums, an interval, order, transitions, crop or fit, shape filters and layouts. Smart pairs can place two portrait photos side by side or stack landscape photos on a portrait screen.
- Under **Display**, configure clock, date, place and weather overlays. Location captions depend on available metadata. Use Light for automatic brightness and Schedule for overnight dimming or screen-off. A wake temporarily returns to normal brightness.
- **Display → Setup → Rotation lock** starts on. Unlock it to follow the accelerometer. Stand the frame upright for 1.5 seconds. Lock it again to keep that orientation. The 180° adjustment is separate for each orientation.
- **Connections → Phone upload** lets guests add photos to existing or new albums. Use **Manage albums** for browsing, trash and restore. Pick a duration and scan the code. Close the session when finished. These temporary HTTP sessions are unencrypted. Use only a trusted LAN and keep the management QR code private.
- Use the power menu before removing the card. [Troubleshooting and SSH](docs/hardware.md) · [Building and testing](docs/development.md)

## Status

This is a hardware-specific community project. The GUI has run on a physical frame. The standalone release builder has a separate emulated boot test. It still needs a fresh-card test on more units, especially portrait sensor direction, brightness across lighting conditions and touch variants.

[MIT license](LICENSE) for original code · [Third-party notices and credits](NOTICES.md)
