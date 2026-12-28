set -eu
docker run --rm --network none -v luma-pf1007l-linux-7210:/src -v "$PWD/upstream/refs/aic/build:/a:ro" -v "$PWD/out/net:/out" pf1007l-uboot-build bash -ec '
cp -r /a/src/SDIO/driver_fw/driver/aic8800 /tmp/driver
export ARCH=arm CROSS_COMPILE=arm-linux-gnueabihf-
make -j10 M=/tmp/driver modules
mkdir -p /out/lib/modules
for k in bsp fdrv;do arm-linux-gnueabihf-strip -g /tmp/driver/aic8800_$k/aic8800_$k.ko -o /out/lib/modules/aic8800_$k.ko;done'
