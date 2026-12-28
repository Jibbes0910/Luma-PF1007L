#!/bin/bash
# Runs only in the pack container. All device names here are image files.
set -euo pipefail
mib=$1
img=/dest/Luma-PF1007L.img
test "$mib" -ge 512 && test "$mib" -le 240000 || exit 1
test ! -e "$img"
mkdir -p root/{dev,proc,sys,card,lib/firmware/silead,tmp,run,root/.ssh,photos,var,usr/bin,sbin} card
cp -a /b/net/. root/
install -m 644 /input/gsl_m86_hd.fw root/lib/firmware/silead/
install -m 644 /input/localtime root/etc/
install -m 755 /system/{dhcp,start,lease,network,sshserver} root/
install -m 644 /system/etc/inittab root/etc/
install -m 755 /system/forecast /b/{luma,luma-rpc,weather,slideshow.original} root/bin/
install -m 755 /system/launcher root/bin/slideshow
if test -f /input/authorized_keys; then
 install -m 600 /input/authorized_keys root/root/.ssh/
 install -m 600 /input/hostkey card/
fi
for f in wifi.conf weather.json; do
 if test -f "/input/$f"; then install -m 600 "/input/$f" card/; fi
done
ln -s /run root/var/run
chmod 1777 root/tmp
chmod 700 root/root root/root/.ssh
echo 'root:x:0:0:Frame:/root:/bin/sh' >root/etc/passwd
echo 'root:x:0:' >root/etc/group
echo /bin/sh >root/etc/shells
printf '#!/bin/busybox sh\n/bin/busybox --install -s /bin\nexec /bin/busybox init\n' >root/init
chmod 755 root/init
chown -R 0:0 root
(cd root; find . -print0 | cpio --null -o -H newc | gzip -2 >../card/init.gz)
cp /b/zImage card/
cp /b/sun8i-a33-pf1007l.dtb card/frame.dtb
test "$(fdtget card/frame.dtb /soc/mmc@1c11000 status)" = disabled
echo 30 >card/seconds.txt
echo 0 >card/flip.txt
cat >card/README.txt <<'END'
Copy JPEG or PNG photos into FRAMEPICS/Photos, then eject safely. Subfolders work.
Use seconds.txt for the display interval (3 to 86400).
If upside down, change flip.txt from 0 to 1.
Tap to advance if the touchscreen is supported.
Power off before removing the card. Keep the boot volume private. It holds network and host keys after setup.
END
cat >boot.cmd <<'END'
setenv bootargs "quiet loglevel=3 console=tty0 consoleblank=0 vt.global_cursor_default=0 rdinit=/init panic=0"
if load mmc 0:1 ${kernel_addr_r} /zImage && load mmc 0:1 ${fdt_addr_r} /frame.dtb && load mmc 0:1 ${ramdisk_addr_r} /init.gz; then
 bootz ${kernel_addr_r} ${ramdisk_addr_r}:${filesize} ${fdt_addr_r}
fi
END
mkimage -A arm -T script -C none -n "Photo frame" -d boot.cmd card/boot.scr
truncate -s "$((124))M" fat
mkfs.vfat -F 32 -n FRAMEBOOT -h 8192 fat
mcopy -i fat -s card/* ::
fsck.fat -n fat
truncate -s 0 "$img"
truncate -s "${mib}M" "$img"
p2=$(((mib-128)*2048))
printf 'start=8192,size=253952,type=c,bootable\nstart=262144,size=%s,type=c\n' "$p2" | sfdisk "$img"
truncate -s "$((mib-128))M" pics
mkfs.vfat -F 32 -n FRAMEPICS -h 262144 pics
mmd -i pics ::Photos
fsck.fat -n pics
dd if=pics of="$img" bs=1M seek=128 conv=notrunc,sparse
dd if=/u/u-boot-pf1007l-L.bin of="$img" bs=1024 seek=8 conv=notrunc
dd if=fat of="$img" bs=1M seek=4 conv=notrunc,sparse
mdir -i "$img"@@4194304 ::
