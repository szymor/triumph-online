#!/usr/bin/env python3
"""Exports the original game's graphics, sounds, levels and rules.

Usage: export.py ORIGINAL.exe ASSETS_DIR RULES_DIR [--soundfont FILE.sf2]

Music is stored as MIDI. With a SoundFont it is also rendered to OGG, which is what the game plays.
Needs numpy, Pillow and ffmpeg, and fluidsynth for the music.
"""

import argparse
import json
import os
import re
import struct
import subprocess
import tempfile
from concurrent.futures import ThreadPoolExecutor

from PIL import Image

import events
import fusion
import midi

PAGE = 2048  # atlas size, small enough for any graphics card and WebGL
ANIMATIONS = ("stopped", "walking", "running", "appearing", "disappearing", "bouncing", "shooting", "jumping",
              "falling", "climbing", "crouch down", "stand up")
MOVEMENTS = {3: "eight directions", 4: "ball", 5: "path"}
SOLID = ("shape", "box")
GAIN = "0.14"  # low enough that the loudest track does not clip. Afterwards, every track gets the same loudness:
LOUDNESS = -20  # LUFS
PEAK = -1  # dB. A track with higher peaks stays quieter
# Large SoundFonts do not fit in memory, so only the instruments that a track uses are loaded.
SYNTH = ("-o", "synth.dynamic-sample-loading=1", "-o", "synth.polyphony=1024")


def slug(text):
    return re.sub(r"[^a-z0-9]+", "-", text.lower()).strip("-")


def write_json(path, value):
    """Writes one entry per line, so that changes are easy to review."""
    def line(v):
        return json.dumps(v, ensure_ascii=False)

    parts = []
    for key, v in value.items():
        if isinstance(v, list) and v and isinstance(v[0], (dict, list)):
            body = "[\n" + ",\n".join("    " + line(x) for x in v) + "\n  ]"
        else:
            body = line(v)
        parts.append(f"  {line(str(key))}: {body}")
    with open(path, "w", encoding="utf-8") as f:
        f.write("{\n" + ",\n".join(parts) + "\n}\n")


def pack(sizes):
    """Places rectangles on pages in rows. Returns {key: (page, x, y)} and each page's height."""
    places, heights, page, x, y, row = {}, [], 0, 0, 0, 0
    for key, (w, h) in sorted(sizes.items(), key=lambda s: (-s[1][1], -s[1][0], s[0])):
        if x + w > PAGE:
            x, y, row = 0, y + row, 0
        if y + h > PAGE:
            heights.append(y)
            page, x, y, row = page + 1, 0, 0, 0
        places[key] = (page, x, y)
        # One empty pixel between images stops them bleeding into each other when scaled.
        x, row = x + w + 1, max(row, h + 1)
    return places, heights + [min(y + row, PAGE)]


def export_images(app, out, pool):
    """Writes the atlas pages and their index. Returns the jobs that save the pages."""
    places, heights = pack({h: (i.width, i.height) for h, i in app.images.items()})
    pages = [Image.new("RGBA", (PAGE, h)) for h in heights]
    index = {}
    for handle, i in sorted(app.images.items()):
        page, x, y = places[handle]
        pages[page].paste(Image.frombytes("RGBA", (i.width, i.height), i.rgba()), (x, y))
        index[handle] = [page, x, y, i.width, i.height, *i.hotspot, *i.action]
    write_json(f"{out}/images.json", index)
    return [pool.submit(page.save, f"{out}/sprites-{n}.png", optimize=True) for n, page in enumerate(pages)]


def describe_object(app, obj):
    d = {"name": obj.name}
    if obj.opacity < 1:
        d["opacity"] = obj.opacity
    if obj.blend:
        d["blend"] = obj.blend
    m = obj.movement
    if m and m.kind in MOVEMENTS:
        d["movement"] = {"kind": MOVEMENTS[m.kind], "movesAtStart": m.moves_at_start, "directions": m.directions}
        if m.kind == 5:
            loops, returns, back_and_forth, steps = m.path()
            d["movement"].update(loops=loops, returnsToStart=returns, backAndForth=back_and_forth, steps=steps)
        elif m.kind == 4:
            speed, _, _, _, deceleration = struct.unpack_from("<5H", m.data)
            d["movement"].update(speed=speed, deceleration=deceleration)
        else:
            speed, acceleration, deceleration = struct.unpack_from("<3H", m.data)
            d["movement"].update(speed=speed, acceleration=acceleration, deceleration=deceleration)
    if obj.animations:
        d["animations"] = {
            ANIMATIONS[n] if n < len(ANIMATIONS) else f"user {n}": {
                direction: {"speed": [a.min_speed, a.max_speed], "repeat": a.repeat, "backTo": a.back_to,
                            "images": a.images}
                for direction, a in directions.items()}
            for n, directions in obj.animations.items()}
    for key, transition in (("fadeIn", obj.fade_in), ("fadeOut", obj.fade_out)):
        if transition:
            d[key] = dict(zip(("effect", "ms"), transition))
    if obj.kind == fusion.TEXT:
        d["text"] = obj.paragraphs
    if obj.kind == fusion.COUNTER:
        at = fusion.u16(obj.data, 10) + 2
        d["counter"] = dict(zip(("start", "min", "max"), struct.unpack_from("<3i", obj.data, at)))
        display = fusion.u16(obj.data, 12)
        if display:
            # Style 1 shows digits (0-9 - + . e), style 4 shows one image per value.
            style, _, count = struct.unpack_from("<3H", obj.data, display + 10)
            if style in (1, 4):
                d["counter"]["style"] = {1: "digits", 4: "images"}[style]
                d["counter"]["images"] = list(struct.unpack_from(f"<{count}H", obj.data, display + 16))
    return d


def export_objects(app, out):
    """Writes the distinct objects and returns {handle: key}.

    The original copies an object into every level that uses it. Identical copies become one entry here."""
    objects, keys, seen = {}, {}, {}
    for handle, obj in app.objects.items():
        if obj.kind in (fusion.BACKDROP, fusion.QUICK_BACKDROP):
            continue
        d = describe_object(app, obj)
        same = json.dumps(d, sort_keys=True)
        if same not in seen:
            key, n = obj.name, 2
            while key in objects:
                key, n = f"{obj.name} ({n})", n + 1
            objects[key] = d
            seen[same] = key
        keys[handle] = seen[same]
    write_json(f"{out}/objects.json", objects)
    return keys


def backdrop(obj, instance):
    d = {"x": instance.x, "y": instance.y}
    if obj.colour:
        d["colour"] = obj.colour
    else:
        d["image"] = obj.image
    if obj.size:
        d["size"] = obj.size
    if obj.opacity < 1:
        d["opacity"] = obj.opacity
    if obj.blend:
        d["blend"] = obj.blend
    if obj.obstacle:
        d["solid"] = SOLID[obj.collision]
    return d


def frame_music(frame):
    """The music that the frame's first music action plays."""
    for rule in events.rules(frame.events):
        for a in rule.actions:
            if a.kind == events.SOUND and a.params and a.params[0][0] == 7:
                return slug(fusion.cstring(a.params[0][1][4:]))
    return None


def export_frames(app, out, rules_dir, keys):
    printer = events.Printer(app)
    missions = [n for n, f in enumerate(app.frames)
                if any(app.objects[i.object].name == "Mission Complete" for i in f.instances)]
    os.makedirs(f"{out}/levels", exist_ok=True)
    os.makedirs(f"{out}/screens", exist_ok=True)
    os.makedirs(rules_dir, exist_ok=True)
    for n, frame in enumerate(app.frames):
        d = {"name": frame.name, "size": [frame.width, frame.height], "background": frame.background,
             "music": frame_music(frame), "backdrops": [], "objects": []}
        for i in frame.instances:
            obj = app.objects[i.object]
            if obj.kind in (fusion.BACKDROP, fusion.QUICK_BACKDROP):
                d["backdrops"].append(backdrop(obj, i))
            else:
                placed = {"object": keys[i.object], "x": i.x, "y": i.y}
                if i.parent_type:
                    placed["template"] = True
                d["objects"].append(placed)
        if n in missions:
            name = f"levels/{missions.index(n) + 1}-{slug(frame.name)}"
        else:
            name = f"screens/{n:02d}-{slug(frame.name)}"
        write_json(f"{out}/{name}.json", d)
        with open(f"{rules_dir}/{name.split('/')[1]}.txt", "w", encoding="utf-8") as f:
            f.write(printer.frame(frame) + "\n")


def encode(source, target, *options):
    subprocess.run(["ffmpeg", "-loglevel", "error", "-y", "-i", source, "-map_metadata", "-1", "-fflags", "+bitexact",
                    "-flags:a", "+bitexact", "-c:a", "libvorbis", *options, target], check=True)


def export_sound(sound, out, tmp):
    fmt_size = 18 + fusion.u16(sound.data, 16)
    length = fusion.u32(sound.data, fmt_size)
    samples = sound.data[fmt_size + 4:]
    if len(samples) != length:
        raise ValueError(f"sound {sound.name}: expected {length} bytes of samples, found {len(samples)}")
    fmt = sound.data[:fmt_size]
    body = b"WAVEfmt " + struct.pack("<I", len(fmt)) + fmt + b"data" + struct.pack("<I", length) + samples
    wav = f"{tmp}/{sound.handle}.wav"
    with open(wav, "wb") as f:
        f.write(b"RIFF" + struct.pack("<I", len(body)) + body)
    encode(wav, f"{out}/sounds/{slug(sound.name)}.ogg", "-q:a", "5")


def loudness(path):
    """Returns the loudness in LUFS and the highest peak in dB."""
    text = subprocess.run(["ffmpeg", "-hide_banner", "-nostats", "-i", path, "-af", "ebur128=peak=true:framelog=quiet",
                           "-f", "null", "-"], check=True, capture_output=True, text=True).stderr
    text = text[text.rindex("Summary:"):]
    return tuple(float(re.search(name + r":\s+(\S+)", text).group(1)) for name in ("I", "Peak"))


def export_music(music, out, tmp, soundfont, looped):
    source = f"{out}/midi/{slug(music.name)}.mid"
    with open(source, "wb") as f:
        f.write(music.data)
    if soundfont:
        wav = f"{tmp}/{slug(music.name)}.wav"
        subprocess.run(["fluidsynth", "-ni", "-q", *SYNTH, "-g", GAIN, "-r", "44100", "-F", wav, soundfont, source],
                       check=True, stdout=subprocess.DEVNULL)
        # FluidSynth lets the last notes fade out after the end. In a loop that would be a pause.
        cut = ["-t", f"{midi.length(music.data):.3f}"] if looped else []
        now, peak = loudness(wav)
        gain = min(LOUDNESS - now, PEAK - peak)
        encode(wav, f"{out}/music/{slug(music.name)}.ogg", *cut, "-af", f"volume={gain:.2f}dB", "-q:a", "4")
        os.remove(wav)


def export_pictures(original, out):
    """The endings load two pictures from files next to the game. The colour of the top left corner is transparent."""
    for name in ("granade", "smallship"):
        picture = Image.open(f"{os.path.dirname(original) or '.'}/{name}.bmp").convert("RGBA")
        key = picture.getpixel((0, 0))
        picture.putdata([(0, 0, 0, 0) if p == key else p for p in picture.getdata()])
        picture.save(f"{out}/screens/{name}.png", optimize=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("original")
    parser.add_argument("out")
    parser.add_argument("rules")
    parser.add_argument("--soundfont")
    args = parser.parse_args()

    app = fusion.load(args.original)
    os.makedirs(f"{args.out}/sounds", exist_ok=True)
    os.makedirs(f"{args.out}/midi", exist_ok=True)
    os.makedirs(f"{args.out}/music", exist_ok=True)
    keys = export_objects(app, args.out)
    export_frames(app, args.out, args.rules, keys)
    export_pictures(args.original, args.out)
    looped = {frame_music(f) for f in app.frames}
    with tempfile.TemporaryDirectory() as tmp, ThreadPoolExecutor(6) as pool:
        jobs = export_images(app, args.out, pool)
        jobs += [pool.submit(export_sound, s, args.out, tmp) for s in app.sounds.values()]
        jobs += [pool.submit(export_music, m, args.out, tmp, args.soundfont, slug(m.name) in looped)
                 for m in sorted(app.music, key=lambda m: -midi.length(m.data))]
        for job in jobs:
            job.result()


if __name__ == "__main__":
    main()
