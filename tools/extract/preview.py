#!/usr/bin/env python3
"""Draws a level from the exported files, to check that the export is complete.

Usage: preview.py ASSETS_DIR LEVEL.json OUTPUT.png [--compare SCREENSHOT.png]

With --compare it prints how much of the picture matches a screenshot of the original. Moving units, pickups and the
status bar differ between runs, so a perfect match is not expected.
"""

import argparse
import json

import numpy as np
from PIL import Image

# Objects that stay where the level puts them. The rest are units, or templates kept outside the level.
FIXED = ("Egg", "canister", "drum", "Door", "computer", "glass", "Breakable", "telepad", "cannon", "chemical", "allarm",
         "Grenade", "Gun", "locked", "Crystal")


class Assets:
    def __init__(self, path):
        self.images = json.load(open(f"{path}/images.json", encoding="utf-8"))
        self.objects = json.load(open(f"{path}/objects.json", encoding="utf-8"))
        pages = 1 + max(i[0] for i in self.images.values())
        self.pages = [Image.open(f"{path}/sprites-{n}.png").convert("RGBA") for n in range(pages)]

    def image(self, handle):
        page, x, y, w, h, *_ = self.images[str(handle)]
        return self.pages[page].crop((x, y, x + w, y + h))


def faded(picture, opacity):
    if opacity < 1:
        picture.putalpha(picture.getchannel("A").point(lambda v: int(v * opacity)))
    return picture


def tiled(tile, size):
    out = Image.new("RGBA", tuple(size))
    for y in range(0, size[1], tile.height):
        for x in range(0, size[0], tile.width):
            out.paste(tile, (x, y))
    return out


def draw(assets, level):
    canvas = Image.new("RGBA", tuple(level["size"]), (*level["background"], 255))

    def put(picture, x, y, blend=None):
        layer = Image.new("RGBA", canvas.size)
        layer.paste(picture, (x, y))
        if blend == "or":
            mixed = np.asarray(canvas) | np.asarray(layer)
            layer = Image.composite(Image.fromarray(mixed), Image.new("RGBA", canvas.size), layer.getchannel("A"))
        canvas.alpha_composite(layer)

    for b in level["backdrops"]:
        if "colour" in b:
            picture = Image.new("RGBA", tuple(b["size"]), (*b["colour"], 255))
        else:
            picture = assets.image(b["image"])
            if "size" in b:
                picture = tiled(picture, b["size"])
        put(faded(picture, b.get("opacity", 1)), b["x"], b["y"], b.get("blend"))
    for o in level["objects"]:
        if o.get("template"):
            continue
        obj = assets.objects[o["object"]]
        if "stopped" in obj.get("animations", {}) and any(word in obj["name"] for word in FIXED):
            handle = next(iter(obj["animations"]["stopped"].values()))["images"][0]
            hotspot = assets.images[str(handle)][5:7]
            put(faded(assets.image(handle), obj.get("opacity", 1)), o["x"] - hotspot[0],
                o["y"] - hotspot[1], obj.get("blend"))
    return canvas.convert("RGB")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("assets")
    parser.add_argument("level")
    parser.add_argument("output")
    parser.add_argument("--compare")
    args = parser.parse_args()
    level = json.load(open(args.level, encoding="utf-8"))
    picture = draw(Assets(args.assets), level)
    picture.save(args.output)
    if args.compare:
        shot = Image.open(args.compare).convert("RGB")
        a, b = np.asarray(picture).astype(int), np.asarray(shot).astype(int)
        # The status bar covers the top 32 rows.
        same = (abs(a - b).max(axis=2) <= 16)[32:]
        print(f"{level['name']}: {100 * same.mean():.2f}% of the pixels match")


if __name__ == "__main__":
    main()
