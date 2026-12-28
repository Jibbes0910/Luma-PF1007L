#!/bin/bash
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
# The pinned script's first four stages fetch and patch the SDIO source.
sed '/^# ---- 5\. kernel headers package/,$d' upstream/wifi/build.sh >upstream/wifi/luma-prepare.sh
bash upstream/wifi/luma-prepare.sh
mkdir -p out/net/lib/firmware/aic8800_fw/SDIO
git -C upstream/refs/aic/radxa-pkg_aic8800 archive e9e43ed79c50483080e9bcdfb08caeeb869d7191 src/SDIO/driver_fw/fw/aic8800DC | tar -x -C out/net/lib/firmware/aic8800_fw/SDIO --strip-components=4
test -s out/net/lib/firmware/aic8800_fw/SDIO/aic8800DC/fw_adid_8800dc_u02h.bin
bash "$repo/build/driver.sh"
