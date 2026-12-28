#!/bin/bash
set -euo pipefail
# Keep the host-side firmware extraction directory writable with rootful Docker.
mkdir -p out/net/lib/firmware
docker run --rm --platform linux/arm/v7 -v "$PWD/out:/out" alpine:3.23 sh -ec '
apk add --no-cache wpa_supplicant dropbear wireless-regdb tzdata ca-certificates
mkdir -p /out/net/bin /out/net/lib/firmware /out/net/etc/ssl/certs
cp /bin/busybox /out/net/bin/
for prog in wpa_supplicant dropbear; do
 bin=$(which "$prog")
 cp "$bin" /out/net/bin/
 ldd "$bin" | awk "{print \$3}" | grep "^/" | while read lib; do cp -L "$lib" /out/net/lib/; done
done
cp -L /lib/ld-musl-armhf.so.1 /out/net/lib/
cp -L /lib/firmware/regulatory.db* /out/net/lib/firmware/
cp /etc/ssl/certs/ca-certificates.crt /out/net/etc/ssl/certs/
cp -r /usr/share/zoneinfo /out/
chroot /out/net /bin/wpa_supplicant -v
chroot /out/net /bin/dropbear -V
'
