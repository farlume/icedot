#!/usr/bin/env python3
"""Generates the app icons from the default bot avatar (a dark dot with two
slanted eyes, geometry as in composeApp BotAvatar.kt "circle").

    python3 tools/icon/make_icons.py

Writes the iOS AppIcon, the macOS .icns and the desktop window PNG. The Android icon is a
vector drawable (androidApp/src/androidMain/res/drawable/ic_launcher_foreground.xml)
using the same numbers.
"""
import math
import os
import shutil
import subprocess
import tempfile

from PIL import Image, ImageDraw

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
BG = (0xFA, 0xFA, 0xFA)
INK = (0x11, 0x11, 0x11)
SS = 4  # supersampling


def draw_dot(d, cx, cy, unit):
    """The avatar in a unit-sized box centred on (cx, cy)."""
    x0, y0 = cx - unit / 2, cy - unit / 2
    r = 0.44 * unit
    d.ellipse([cx - r, y0 + 0.5 * unit - r, cx + r, y0 + 0.5 * unit + r], fill=INK)
    ex, ey = x0 + 0.5 * unit, y0 + 0.42 * unit
    half, gap, w = 0.045 * unit, 0.075 * unit, 0.055 * unit
    t = math.radians(-28)
    for off in (-gap, gap):
        x = ex + off
        a = (x + half * math.sin(t), ey - half * math.cos(t))
        b = (x - half * math.sin(t), ey + half * math.cos(t))
        d.line([a, b], fill="white", width=round(w))
        for px, py in (a, b):
            d.ellipse([px - w / 2, py - w / 2, px + w / 2, py + w / 2], fill="white")


def render(size, dot_frac, rounded=None):
    """size px square; the dot's box is dot_frac of it; rounded = (inset, radius) for macOS."""
    big = size * SS
    img = Image.new("RGBA", (big, big), (0, 0, 0, 0) if rounded else BG + (255,))
    d = ImageDraw.Draw(img)
    if rounded:
        inset, radius = rounded[0] * big, rounded[1] * big
        d.rounded_rectangle([inset, inset, big - inset, big - inset], radius=radius, fill=BG + (255,), outline=(0xE2, 0xE2, 0xE4, 255), width=SS)
    draw_dot(d, big / 2, big / 2, dot_frac * big)
    return img.resize((size, size), Image.LANCZOS)


def main():
    # iOS: one 1024 opaque square; iOS applies the mask.
    ios = os.path.join(ROOT, "iosApp/Sources/Assets.xcassets/AppIcon.appiconset")
    os.makedirs(ios, exist_ok=True)
    render(1024, 0.66).convert("RGB").save(os.path.join(ios, "AppIcon-1024.png"))
    with open(os.path.join(ios, "Contents.json"), "w") as f:
        f.write('{\n  "images" : [\n    { "filename" : "AppIcon-1024.png", "idiom" : "universal", "platform" : "ios", "size" : "1024x1024" }\n  ],\n  "info" : { "author" : "xcode", "version" : 1 }\n}\n')
    with open(os.path.join(ROOT, "iosApp/Sources/Assets.xcassets/Contents.json"), "w") as f:
        f.write('{\n  "info" : { "author" : "xcode", "version" : 1 }\n}\n')

    # macOS / desktop: Big Sur style rounded square with margin.
    desk = os.path.join(ROOT, "composeApp/icons")
    os.makedirs(desk, exist_ok=True)
    mac = lambda s: render(s, 0.56, rounded=(100 / 1024, 185 / 1024))
    res = os.path.join(ROOT, "composeApp/src/jvmMain/resources")
    os.makedirs(res, exist_ok=True)
    mac(512).save(os.path.join(res, "icedot.png"))  # window / dock icon when run from Gradle
    tmp = tempfile.mkdtemp()
    iconset = os.path.join(tmp, "icedot.iconset")
    os.makedirs(iconset)
    for s in (16, 32, 128, 256, 512):
        mac(s).save(os.path.join(iconset, f"icon_{s}x{s}.png"))
        mac(s * 2).save(os.path.join(iconset, f"icon_{s}x{s}@2x.png"))
    subprocess.run(["iconutil", "-c", "icns", iconset, "-o", os.path.join(desk, "icedot.icns")], check=True)
    shutil.rmtree(tmp)
    print("ok")


if __name__ == "__main__":
    main()
