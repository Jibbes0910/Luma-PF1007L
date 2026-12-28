#!/bin/bash
# Run in a private build directory with a 512 MiB image. No network or disks attached.
set -euo pipefail
test "$(wc -c < images/Luma-PF1007L.img)" -eq 536870912
cp images/Luma-PF1007L.img out/test.img
dd if=upstream/image/work/uboot/u-boot-qemu-opipc.bin of=out/test.img bs=1024 seek=8 conv=notrunc
docker run --rm --network none -v "$PWD/out:/b" pf1007l-pack bash -ec '
disk=/b/test.img
mcopy -o -i "$disk"@@4194304 /b/sun8i-h3-orangepi-pc.dtb ::frame.dtb
mcopy -i "$disk"@@4194304 ::boot.scr /tmp/script
tail -c +73 /tmp/script | sed "s/quiet loglevel=3 console=tty0/console=ttyS0,115200/" >cmd
mkimage -A arm -T script -C none -d cmd scr
mcopy -o -i "$disk"@@4194304 scr ::boot.scr'
python3 - <<'PY'
import subprocess,time
from pathlib import Path
log=Path("out/qemu.log")
with log.open("w") as out:
    p=subprocess.Popen(["qemu-system-arm","-M","orangepi-pc","-nographic","-nic","none","-drive","file=out/test.img,format=raw,if=sd,snapshot=on"],stdout=out,stderr=out)
    try:
        for i in range(160):
            time.sleep(.5)
            data=log.read_text(errors="ignore")
            if "Kernel panic" in data or p.poll() is not None:
                raise SystemExit("Boot failed")
            if all(x in data for x in ("Read-only boot volume mounted","Photo volume mounted","Luma launcher ready")):
                print("Both volumes mounted. Launcher reached.")
                break
        else:
            raise SystemExit("Startup timed out")
    finally:
        if p.poll() is None:
            p.terminate()
            p.wait()
PY
