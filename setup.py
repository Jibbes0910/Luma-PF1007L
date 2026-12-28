#!/usr/bin/env python3
"""Build a private PF1007L microSD image without opening a disk for writing."""
import getpass
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import shutil
import struct
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parent
BOARD = "4207b5c2f6d6615bf6a18fb725cc7a77dd532065"
REPO = "https://github.com/pangoleen/ormarch-picture-frame.git"
KERNEL = "https://cdn.kernel.org/pub/linux/kernel/v7.x/linux-7.2.10.tar.xz"


def run(*args):
    subprocess.run(args, check=True)


def script(name, *args):
    run("bash", ROOT / "build" / (name + ".sh"), *args)


def module_from_boot(image):
    """Read only the touch module from a stock Android boot image or raw backup."""
    with image.open("rb") as f:
        for base in (0, 172032 * 512):
            f.seek(base)
            header = f.read(48)
            if header.startswith(b"ANDROID!") and len(header) == 48:
                break
        else:
            raise ValueError("No matching Android boot header")
        kernel, size, page = (struct.unpack_from("<I", header, i)[0] for i in (8, 16, 36))
        if page not in (2048, 4096) or not 0 < size <= 32 << 20 or kernel > 64 << 20:
            raise ValueError("Unsupported Android boot layout")
        f.seek(base + page + ((kernel + page - 1) // page) * page)
        with gzip.GzipFile(fileobj=io.BytesIO(f.read(size))) as gz:
            data = gz.read(64 << 20)
    i = 0
    while data[i:i+6] in (b"070701", b"070702"):
        length = int(data[i+54:i+62], 16)
        n = int(data[i+94:i+102], 16)
        name = data[i+110:i+110+n].rstrip(b"\0").split(b"/")[-1]
        pos = (i + 110 + n + 3) & ~3
        if name == b"gslX680new.ko" and pos + length <= len(data):
            return data[pos:pos+length]
        i = (pos + length + 3) & ~3
    raise ValueError("Touch module missing from the ramdisk")


def touch(source):
    mod = Path("gslX680new.ko")
    if source == "adb":
        run("adb", "pull", "/gslX680new.ko", mod)
    elif source.suffix == ".fw":
        shutil.copyfile(source, "input/gsl_m86_hd.fw")
        return
    elif source.suffix == ".ko":
        shutil.copyfile(source, mod)
    else:
        mod.write_bytes(module_from_boot(source))
    run(sys.executable, "-I", "upstream/image/vendor/extract_gsl_fw.py", mod, "--out", "touch")
    shutil.copyfile("touch/gsl_m86_hd.fw", "input/gsl_m86_hd.fw")


def profile(ssid, password):
    if not 1 <= len(ssid.encode()) <= 32 or not 8 <= len(password.encode()) <= 63:
        raise ValueError("Use a 1–32 byte SSID and an 8–63 byte WPA2 passphrase")
    key = hashlib.pbkdf2_hmac("sha1", password.encode(), ssid.encode(), 4096, 32)
    return ("network={\n    ssid=" + ssid.encode().hex() +
            "\n    key_mgmt=WPA-PSK\n    proto=RSN\n    psk=" + key.hex() + "\n}\n")


def ssh():
    run("ssh-keygen", "-q", "-t", "ed25519", "-C", "luma-client", "-N", "", "-f", "keys/client")
    shutil.copyfile("keys/client.pub", "input/authorized_keys")
    # Only the new server identity directory is mounted. The client key stays on the host.
    Path("server").mkdir()
    run("docker", "run", "--rm", "--platform", "linux/arm/v7", "-v",
        f"{Path.cwd()}/server:/server", "alpine:3.23", "sh", "-ec",
        "apk add --no-cache dropbear >/dev/null; umask 077; "
        "dropbearkey -t ed25519 -f /server/hostkey > /server/public; "
        'chown "$(stat -c %u:%g /server)" /server/public /server/hostkey')
    pub = next(s for s in Path("server/public").read_text().splitlines() if s.startswith("ssh-ed25519 "))
    Path("keys/known_hosts").write_text("luma-frame " + " ".join(pub.split()[:2]) + "\n")
    shutil.copyfile("server/hostkey", "input/hostkey")


def personalize(zone):
    directory = Path("out/zoneinfo").resolve()
    src = (directory / zone).resolve()
    if not src.is_relative_to(directory) or not src.is_file() or not src.read_bytes().startswith(b"TZif"):
        raise ValueError("Unknown IANA time zone")
    shutil.copyfile(src, "input/localtime")
    ssid = input("2.4 GHz WPA2 network name [blank for offline] ")
    if not ssid:
        return
    if not sys.stdin.isatty():
        raise ValueError("Use an interactive terminal for Wi-Fi setup")
    Path("input/wifi.conf").write_text(profile(ssid, getpass.getpass("Wi-Fi password ")))
    if input("Enable key-only root SSH on your trusted LAN? [y/N] ").lower() == "y":
        ssh()
    city = input("Weather city [blank to skip Open-Meteo] ").strip()
    if city:
        lat = float(input("City latitude in decimal degrees "))
        lon = float(input("City longitude in decimal degrees "))
        if not (-90 <= lat <= 90 and -180 <= lon <= 180):
            raise ValueError("Invalid coordinates")
        Path("input/weather.json").write_text(json.dumps(dict(City=city, Latitude=lat, Longitude=lon)))


def main():
    os.umask(0o077)
    for tool in ("git", "docker", "bash", "shasum", "curl", "ssh-keygen", "tar"):
        if not shutil.which(tool):
            raise ValueError("Missing tool " + tool)
    run("docker", "info", "--format", "{{.ServerVersion}}")
    if input("Confirm the Allwinner A33 frame by typing PF1007L ").strip() != "PF1007L":
        return
    donor = input("Path to your module, firmware, boot image or raw backup, or type adb ").strip()
    source = "adb" if donor == "adb" else Path(donor).expanduser().resolve()
    if source != "adb" and not source.is_file():
        raise ValueError("Choose your own firmware input file")
    size = int(input("Image size in MiB, smaller than the card [7168] ") or "7168")
    if not 512 <= size <= 240000:
        raise ValueError("Choose 512–240000 MiB")
    zone = input("IANA time zone [UTC] ").strip() or "UTC"
    work = Path(tempfile.mkdtemp(prefix="Luma-private-", dir=Path.home())).resolve()
    if work.is_relative_to(ROOT):
        raise ValueError("Choose a project folder below your home directory")
    print("Private build directory", work, flush=True)
    os.chdir(work)
    for folder in ("keys", "input", "out/net"):
        Path(folder).mkdir(parents=True)
    run("git", "init", "-q", "upstream")
    run("git", "-C", "upstream", "fetch", "--depth=1", REPO, BOARD)
    run("git", "-C", "upstream", "checkout", "--detach", BOARD)
    touch(source)
    fw = Path("input/gsl_m86_hd.fw").read_bytes()
    if not fw or len(fw) % 8 or len(fw) > 1024 * 1024 or fw[0] != 0xf0:
        raise ValueError("Unexpected Silead firmware layout")
    script("userspace")
    personalize(zone)
    run("curl", "-fL", "--retry", "3", "-o", "linux.tar.xz", KERNEL)
    os.environ["PF1007L_WRITABLE_RECOVERY"] = "0"
    run("bash", "upstream/image/build.sh", "uboot")
    for step in ("kernel", "wifi", "apps"):
        script(step)
    script("pack", str(size))
    print("Private image ready", work / "images/Luma-PF1007L.img")
    print("Keep this folder private. Follow README.md to flash and verify your spare card.")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, subprocess.CalledProcessError, EOFError, KeyboardInterrupt) as exc:
        sys.exit(f"Setup stopped. {exc}")
