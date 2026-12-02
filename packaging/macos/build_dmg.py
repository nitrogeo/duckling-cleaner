#!/usr/bin/env python3
"""Build an unsigned universal macOS tester DMG from Linux or macOS."""

import datetime
import os
import plistlib
import shutil
import struct
import subprocess
import sys
import tempfile
from pathlib import Path

from ds_store import DSStore
from mac_alias import ALIAS_KIND_FILE, Alias, TargetInfo, VolumeInfo
from PIL import Image, ImageDraw, ImageFont, ImageOps


ROOT = Path(__file__).resolve().parents[2]
APP_NAME = "Duckling"
VOLUME_NAME = "Duckling"
OUTPUT = ROOT / "dist" / "duckling-macos-universal-unsigned.dmg"


def required_tool(name, env_name=None):
    path = os.environ.get(env_name) if env_name else None
    path = path or shutil.which(name)
    if not path or not Path(path).is_file():
        raise RuntimeError(f"Required tool not found: {name}")
    return path


def run(command, *, env=None):
    subprocess.run(command, cwd=ROOT, env=env, check=True)


def build_binary(source, output, arch):
    env = os.environ.copy()
    env.update(GOOS="darwin", GOARCH=arch, CGO_ENABLED="0")
    run(["go", "build", "-trimpath", "-ldflags=-s -w", "-o", str(output), str(source)], env=env)


def make_icon(source, output):
    image = Image.open(source).convert("RGBA")
    icon_types = [
        (16, b"icp4"),
        (32, b"icp5"),
        (64, b"icp6"),
        (128, b"ic07"),
        (256, b"ic08"),
        (512, b"ic09"),
        (1024, b"ic10"),
    ]
    import io

    chunks = []
    for size, chunk_type in icon_types:
        resized = ImageOps.fit(image, (size, size), method=Image.Resampling.LANCZOS)
        payload = io.BytesIO()
        resized.save(payload, format="PNG")
        data = payload.getvalue()
        chunks.append(chunk_type + struct.pack(">I", len(data) + 8) + data)
    body = b"".join(chunks)
    output.write_bytes(b"icns" + struct.pack(">I", len(body) + 8) + body)


def make_background(source, output):
    size = (1200, 800)
    image = ImageOps.fit(Image.open(source).convert("RGB"), size, method=Image.Resampling.LANCZOS)
    overlay = Image.new("RGBA", size, (0, 0, 0, 0))
    pixels = overlay.load()
    for y in range(size[1]):
        alpha = int(130 * (1 - y / size[1]) + 70)
        for x in range(size[0]):
            pixels[x, y] = (13, 28, 38, alpha)
    image = Image.alpha_composite(image.convert("RGBA"), overlay)
    draw = ImageDraw.Draw(image)
    font_paths = [
        "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
        "/System/Library/Fonts/Supplemental/Arial.ttf",
    ]
    font_path = next((p for p in font_paths if Path(p).exists()), None)
    title_font = ImageFont.truetype(font_path, 47) if font_path else ImageFont.load_default()
    body_font = ImageFont.truetype(font_path, 20) if font_path else ImageFont.load_default()
    draw.text((76, 62), "Duckling", font=title_font, fill=(255, 246, 224, 255))
    draw.text(
        (80, 126),
        "Drag Duckling to Applications to install",
        font=body_font,
        fill=(255, 246, 224, 235),
    )
    line_y = 420
    draw.line((360, line_y, 825, line_y), fill=(255, 211, 135, 235), width=5)
    draw.polygon(
        [(825, line_y), (800, line_y - 17), (800, line_y + 17)],
        fill=(255, 211, 135, 245),
    )
    image.convert("RGB").save(output, "PNG", optimize=True)


def make_store(stage, background_alias):
    now = datetime.datetime.now()
    volume = VolumeInfo(
        name=VOLUME_NAME,
        creation_date=now,
        fs_type=b"H+",
        disk_type=0,
        attribute_flags=0,
        fs_id=b"\0\0",
        posix_path=f"/Volumes/{VOLUME_NAME}",
    )
    target = TargetInfo(
        kind=ALIAS_KIND_FILE,
        filename="duckling-background.png",
        folder_cnid=0,
        cnid=0,
        creation_date=now,
        creator_code=b"\0" * 4,
        type_code=b"\0" * 4,
        folder_name=".background",
        posix_path="/.background/duckling-background.png",
    )
    alias_data = Alias(volume=volume, target=target, version=3).to_bytes()
    background_alias.write_bytes(alias_data)

    with DSStore.open(str(stage / ".DS_Store"), "w+") as store:
        store["."]["Iloc"] = (100, 100)
        store["."]["bwsp"] = {
            "ContainerShowSidebar": False,
            "WindowBounds": "{{100, 100}, {1200, 800}}",
        }
        store["."]["icvp"] = {
            "arrangeBy": "none",
            "backgroundType": 2,
            "iconSize": 128.0,
            "showIconPreview": True,
            "showItemInfo": False,
            "textSize": 14.0,
        }
        store["."]["vstl"] = (b"type", b"icnv")
        store["Duckling.app"]["Iloc"] = (250, 430)
        store["Applications"]["Iloc"] = (950, 430)
        store["."]["BKGD"] = (
            b"blob",
            struct.pack(">4sI", b"PctB", len(alias_data)),
        )
        store["."]["pict"] = (b"blob", alias_data)


def main():
    if not (ROOT / "art-valley.jpg").is_file():
        raise RuntimeError("art-valley.jpg is required for the DMG background")
    mkisofs = required_tool("mkisofs", "MKISOFS")
    dmg = required_tool("dmg", "DMG")
    lipo = required_tool("llvm-lipo", "LIPO")

    OUTPUT.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="duckling-macos-") as tmp:
        work = Path(tmp)
        builds = work / "build"
        builds.mkdir()
        cli_binaries = {}
        launchers = {}
        for arch in ("arm64", "amd64"):
            cli = builds / f"duckling-{arch}"
            launcher = builds / f"launcher-{arch}"
            build_binary(ROOT / "cmd" / "duckling", cli, arch)
            build_binary(ROOT / "packaging" / "macos" / "launcher.go", launcher, arch)
            cli_binaries[arch] = cli
            launchers[arch] = launcher

        universal_cli = builds / "duckling"
        universal_launcher = builds / "launcher"
        run([lipo, "-create", str(cli_binaries["arm64"]), str(cli_binaries["amd64"]), "-output", str(universal_cli)])
        run([lipo, "-create", str(launchers["arm64"]), str(launchers["amd64"]), "-output", str(universal_launcher)])

        stage = work / "stage"
        app_contents = stage / f"{APP_NAME}.app" / "Contents"
        macos = app_contents / "MacOS"
        resources = app_contents / "Resources"
        macos.mkdir(parents=True)
        resources.mkdir()
        shutil.copy2(universal_cli, macos / "duckling")
        shutil.copy2(universal_launcher, macos / "Duckling Launcher")
        (macos / "duckling").chmod(0o755)
        (macos / "Duckling Launcher").chmod(0o755)
        make_icon(ROOT / "packaging" / "appimage" / "duckling.png", resources / "duckling.icns")

        info = {
            "CFBundleDevelopmentRegion": "en",
            "CFBundleExecutable": "Duckling Launcher",
            "CFBundleIconFile": "duckling.icns",
            "CFBundleIdentifier": "org.nitrogeo.duckling",
            "CFBundleName": "Duckling",
            "CFBundlePackageType": "APPL",
            "CFBundleShortVersionString": "0.1.0",
            "CFBundleVersion": "0.1.0",
            "LSApplicationCategoryType": "public.app-category.utilities",
            "NSAppleEventsUsageDescription": (
                "Duckling opens Terminal to show its interactive storage scanner."
            ),
        }
        with (app_contents / "Info.plist").open("wb") as file:
            plistlib.dump(info, file, sort_keys=True)

        (stage / "Applications").symlink_to("/Applications")
        background_dir = stage / ".background"
        background_dir.mkdir()
        background = background_dir / "duckling-background.png"
        make_background(ROOT / "art-valley.jpg", background)
        make_store(stage, work / "background.alias")
        (stage / "README.txt").write_text(
            "Duckling macOS tester build (unsigned)\n"
            "Universal binary for Intel and Apple Silicon Macs.\n\n"
            "Drag Duckling.app to Applications, then launch it. Duckling opens "
            "Terminal for its interactive interface. macOS may ask for permission "
            "to control Terminal.\n\n"
            "This test build is unsigned and not notarized. If Gatekeeper blocks "
            "it, use System Settings > Privacy & Security > Open Anyway after "
            "attempting to open it. This build has not been tested on macOS.\n",
            encoding="utf-8",
        )

        raw_image = work / "duckling.iso"
        run(
            [
                mkisofs,
                "-V",
                VOLUME_NAME,
                "-D",
                "-R",
                "-apple",
                "-no-pad",
                "-o",
                str(raw_image),
                str(stage),
            ]
        )
        run([dmg, "dmg", str(raw_image), str(OUTPUT)])

    print(OUTPUT)


if __name__ == "__main__":
    try:
        main()
    except (OSError, RuntimeError, subprocess.CalledProcessError) as error:
        print(f"DMG build failed: {error}", file=sys.stderr)
        sys.exit(1)
