# Hardware, access and recovery

## Confirm the board first

The known configuration is an Allwinner A33 PF1007L with an 800 × 1280 JD9365DA-class DSI display, Silead touch (gsl_m86_hd), AIC8800DC SDIO Wi-Fi, an SC7A20-family accelerometer and a front light sensor on LRADC0. Other AiMOR-compatible products may use completely different electronics. Check your model label, Android board information and original firmware. Stop if the chipset, panel or touch controller differs.

## ADB access and backup options

1. On the original Android system, open the authorized AiMOR test app and set the ADB option to **“Is Open”**. Menu access varies by vendor firmware. Use the manufacturer’s access procedure for your frame.
2. Install [Android SDK Platform Tools](https://developer.android.com/tools/releases/platform-tools) and make sure `adb` is on your PATH. For USB, use a data-capable cable and the frame’s data port. A charging cable alone will not work. If the frame does not boot reliably from computer power, stop and check its power requirements. If your firmware explicitly provides network debugging, use its displayed address and port with `adb connect FRAME_IP:PORT` on a trusted network. There is no assumed network port.
3. Accept the authorization prompt if offered. Check the connection and permissions.

```sh
adb devices
adb shell id
adb shell ls -l /gslX680new.ko
```

Look for one line ending in `device`. If it says `unauthorized`, approve the computer on the frame. If the list is empty, check the cable and the “Is Open” setting. The identity can be `uid=2000(shell)` or `uid=0(root)`. The original module in the tested boot image had permissions `-rw-r--r--`. Android runtime restrictions can still affect access.

With exactly one authorized frame connected, enter `adb` at the wizard’s firmware prompt. It runs `adb pull /gslX680new.ko`. You can also pull that file yourself and enter the saved file path.

**ADB enabled and ADB running as root are separate conditions.** A readable module is enough. On a build that supports authorized root debugging, `adb root` requests a daemon restart with elevated permissions. Reconnect and verify with `adb shell id` if needed. If Android refuses, use a matching owner-supplied backup. The wizard never unlocks the bootloader, reads raw partitions from a live device or flashes Android. Disable Android debugging when finished.

### Save a private copy before switching systems

For a readable module, the following commands save the only Android input needed by the builder. Run them in a terminal outside your project.

```sh
umask 077
backup=$(mktemp -d "$HOME/Luma-touch.XXXXXXXX")
adb pull /gslX680new.ko "$backup/gslX680new.ko" && shasum -a 256 "$backup/gslX680new.ko"
```

Save the path printed with the checksum and provide it to setup. This preserves the touch module only. For a full Android backup use the vendor’s supported backup procedure. If the file cannot be read and you lack a matching offline input, stop here. The project does not provide an alternative firmware download.

### Offline inputs

Choose one input from your own frame.

- Original gslX680new.ko module. The pinned extractor checks the Silead data layout.
- Uncompressed legacy Android boot image containing a gzip newc ramdisk, or an uncompressed raw backup with that header at sector 172032. The wizard reads only the needed boot structures and module. Decompress compressed backups privately first.
- A previously extracted matching gsl_m86_hd.fw. Basic file checks cannot establish compatibility.

The build directory includes private files. Do not send it to other users. Keep a separate backup of your original Android data. The wizard does not create one.

## First boot and recovery

Use a spare card and unplug before inserting it. Start with the wall adapter. FRAMEBOOT contains the kernel, device tree, initramfs and optional network settings. FRAMEPICS contains Photos and the hidden .luma folder. Keep the original photos elsewhere too.

- If Android boots, check the exact model and whether you wrote the image to the whole card. Copying an image file into a volume will not boot.
- If touch is misaligned, hold for six seconds for calibration. Follow the landscape targets. If there is no response, verify the firmware came from that frame.
- For basic playback, put an empty file named `safe-mode` inside FRAMEPICS/.luma and restart. Remove it to retry Luma. This fallback still requires a working kernel and panel.
- To return to Android, shut down, disconnect power, remove the microSD and power up. Settings you previously changed in Android may still be enabled.

## Optional network features

Use a trusted 2.4 GHz WPA2 network with DHCP. A blank network name keeps the frame offline. Without a valid clock, scheduled features wait for the time to be set. The startup service attempts NTP on a connected frame when the clock year is earlier than 2026 and weather refresh has not been disabled. A later incorrect clock can persist without a successful forecast response. Check the displayed time before relying on scheduled sleep. Weather is an opt-in hourly request to Open-Meteo with the coordinates you supply. To change it, power off and edit weather.json on FRAMEBOOT. Remove the file to stop requests.

If you enable SSH, setup generates a dedicated client key and a new Dropbear host key. The client key has no passphrase. Keep the keys directory private. From the private build folder, use the IP shown in Connections.

```sh
ssh -i keys/client -o IdentitiesOnly=yes -o HostKeyAlias=luma-frame -o UserKnownHostsFile=keys/known_hosts -o StrictHostKeyChecking=yes root@FRAME_IP
```

Replace FRAME_IP with the actual address. This is a root shell. Do not forward the service to the Internet. The card contains a reusable network credential and the server identity. Losing the card warrants changing the network password and provisioning a new identity.


### Changing networks

The network scripts expect a private IPv4 DHCP address, a gateway and a subnet prefix between /16 and /30. Guest networks that isolate clients can block phone access. To change the network, keep the current card as a backup and run the wizard again for a spare card with the new SSID and password. Copy your photos and settings from FRAMEPICS after shutting down. Use the new SSH client key and host pin if SSH is enabled. To go offline, power down and remove wifi.conf from FRAMEBOOT. Treat backups of this file like the Wi-Fi password.
