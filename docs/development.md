# Building and testing

The wizard runs locally. Each invocation creates a separate private folder under the home directory. Keep this folder outside any repository. No existing image, SSH identity, private library, local Docker build cache or hardware backup is required in the checkout.

## Test the interface without hardware

Run from the repository root with Docker and a working Internet connection.

```sh
repo="$PWD"
work=$(mktemp -d)
cd "$work"
bash "$repo/build/apps.sh"
docker run --rm --network none -v "$PWD/out:/out" golang:1.26-alpine /out/render --preview /out/demo
```

Open out/demo to see generated PNGs. The app tests run under Linux. The build also cross-compiles ARMv7 executables. The sample renderer draws invented scenes without reading a photo library.

## Build flow

- setup.py fetches a pinned board support revision, extracts touch data locally and collects optional network settings. The wizard leaves its private output separate from Git.
- The upstream U-Boot build checks the SPL size, DRAM parameters and disabled internal storage slot. build/kernel.sh verifies the Linux tarball, applies the board panel patch and configures the display, touchscreen, backlight, Wi-Fi and removable storage.
- build/wifi.sh prepares the pinned Radxa sources and compiles matching kernel modules. build/userspace.sh stages the ARM Alpine runtime. Container tags and Alpine package releases can change, so separate builds can differ.
- build/apps.sh builds Luma from src, the basic fallback, the local socket client and the optional weather helper. system contains BusyBox startup services. The GUI uses the framebuffer and evdev directly. Run display mode only on matching hardware, as its sensor code accesses board registers.
- build/pack.sh assembles an image file with two FAT volumes. The GUI binaries are inside the initramfs. Rebuild and flash a spare card when updating. Back up your Photos and .luma data before replacing an existing card.

## Emulated boot

Install qemu-system-arm. Choose a 512 MiB image in setup.py for this test. From the resulting private directory run `bash /path/to/Luma-PF1007L/build/test-boot.sh`. The test copies the image, substitutes the Orange Pi PC emulator bootloader and device tree, disables networking and checks both mounts and launcher startup. It cannot validate real PF1007L display, touch, sensors, power or Wi-Fi.

Before reporting an issue, remove personal filenames, device identifiers, network addresses and locations from logs. Never attach card images, firmware files, Wi-Fi profiles, QR codes, private keys or raw backups.


## Build caches and local diagnostics

The kernel and Wi-Fi builds share the Docker volume `luma-pf1007l-linux-7210`. Do not run two builds against it concurrently. A marker inside the volume skips kernel extraction and patching on subsequent builds. When changing source revisions or patches, use a fresh Docker environment or remove only that disposable volume after all builds finish. The builder also reuses locally tagged `pf1007l-uboot-build` and `pf1007l-pack` images. Use a clean Docker environment when checking a release from scratch.

The local `luma-rpc` client communicates with the GUI over /run/luma.sock. The launcher checks /status. Administrators with shell access can also list albums, obtain a screen preview or send control actions. These diagnostics do not open a TCP listener. Output can include private filenames or photographs.
