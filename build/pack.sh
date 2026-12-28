#!/bin/bash
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
mkdir -p images
docker image inspect pf1007l-pack >/dev/null 2>&1 || docker build -t pf1007l-pack - < "$repo/build/Dockerfile"
docker run --rm --network none -v "$PWD/out:/b:ro" -v "$PWD/upstream/image/work/uboot:/u:ro" \
 -v "$PWD/input:/input:ro" -v "$PWD/images:/dest" -v "$repo/system:/system:ro" \
 -v "$repo/build/assemble.sh:/assemble:ro" pf1007l-pack bash /assemble "$1"
(cd images; shasum -a 256 Luma-PF1007L.img > SHA256SUMS)
