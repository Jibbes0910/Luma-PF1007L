#!/bin/bash
set -eo pipefail
echo '2feaa70453e91f541be6a5c9078d8168e081af45a3d9718054850538cff2ebf3  linux.tar.xz' | shasum -a 256 -c -
docker run --rm -v luma-pf1007l-linux-7210:/src -v "$PWD/linux.tar.xz:/linux.tar.xz:ro" -v "$PWD/upstream/kernel:/board:ro" -v "$PWD/out:/out" pf1007l-uboot-build bash -ec '
export ARCH=arm CROSS_COMPILE=arm-linux-gnueabihf-
if [ ! -f .patched ]; then
tar -xJf /linux.tar.xz --strip-components=1
patch -p1 < /board/patches/v7.2.10/0001-*.patch
touch .patched
fi
cp /board/dts/sun8i-a33-pf1007l.dts arch/arm/boot/dts/allwinner/
make -s sunxi_defconfig
for k in DEVTMPFS BLK_DEV_INITRD RD_GZIP FAT_FS VFAT_FS NLS_CODEPAGE_437 NLS_ISO8859_1 NLS_UTF8 INPUT_EVDEV INPUT_TOUCHSCREEN TOUCHSCREEN_SILEAD FW_LOADER DRM DRM_SUN4I DRM_SUN6I_DSI DRM_SUN8I_DW_HDMI DRM_PANEL_JADARD_JD9365DA_H3 DRM_FBDEV_EMULATION FB_CORE FB_DEVICE BACKLIGHT_PWM PWM_SUN4I MFD_AXP20X_RSB REGULATOR_AXP20X I2C_MV64XXX MMC MMC_BLOCK MMC_SUNXI TMPFS VFP NEON ARM_ARCH_TIMER; do scripts/config -e "$k"; done
scripts/config -e MODULES -e WLAN -e WIRELESS -e CFG80211 -e RFKILL -e PACKET -e UNIX -e INET -e NET -e CRYPTO_AES -e CRYPTO_CCM -e CRYPTO_GCM -e CRYPTO_CMAC -e CRYPTO_SHA256 -e CRYPTO_HMAC -e CRYPTO_SHA1 -e NETFILTER -e NETFILTER_ADVANCED -e NETFILTER_XTABLES -e IP_NF_IPTABLES -e IP_NF_FILTER -e IP_NF_IPTABLES_LEGACY -e NETFILTER_XTABLES_LEGACY -d IPV6 -d BT -d USB_GADGET -d LOCALVERSION_AUTO -d DRM_LIMA -d DRM_PANFROST
make -s olddefconfig
cp .config /out/config
make -s -j10 modules zImage allwinner/sun8i-a33-pf1007l.dtb allwinner/sun8i-h3-orangepi-pc.dtb
cp arch/arm/boot/zImage arch/arm/boot/dts/allwinner/sun8i-a33-pf1007l.dtb arch/arm/boot/dts/allwinner/sun8i-h3-orangepi-pc.dtb /out/
'
