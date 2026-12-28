"""Reads the application stored inside a Multimedia Fusion 1.5 executable."""

import struct
from dataclasses import dataclass, field

import numpy as np

from inflate import unpack

# Object types.
BACKDROP = 0
QUICK_BACKDROP = 1
ACTIVE = 2
TEXT = 3
QUESTION = 4
SCORE = 5
LIVES = 6
COUNTER = 7

_LAST = 0x7F7F

# The original's names for the effects that its objects use.
TRANSITIONS = {b"STDTFADE": "fade", b"STDTZOOM": "zoom", b"STDTMOSA": "mosaic", b"STDTDOOR": "door", b"SFTRCFAD": "burn"}


def u16(data, at):
    return struct.unpack_from("<H", data, at)[0]


def i16(data, at):
    return struct.unpack_from("<h", data, at)[0]


def u32(data, at):
    return struct.unpack_from("<I", data, at)[0]


def cstring(data):
    return data.split(b"\0")[0].decode("cp1252")


@dataclass
class Image:
    handle: int
    width: int
    height: int
    hotspot: tuple
    action: tuple
    pixels: bytes  # 16 bits per pixel, 5 bits per channel

    def rgba(self):
        """32-bit pixels. Black is the transparent colour."""
        p = np.frombuffer(self.pixels, "<u2").astype(np.uint32)
        channels = [(p >> shift & 31) * 255 // 31 for shift in (10, 5, 0)]
        return np.stack(channels + [(p & 0x7FFF != 0) * 255], axis=1).astype(np.uint8).tobytes()


@dataclass
class Direction:
    min_speed: int  # percent of one image per tick
    max_speed: int
    repeat: int  # 0 loops for ever
    back_to: int
    images: list


@dataclass
class Movement:
    player: int
    kind: int  # 3 is eight directions, 4 is bouncing ball, 5 is path
    moves_at_start: bool
    directions: int  # bit mask of the 32 possible starting directions
    data: bytes

    @property
    def speed(self):
        """Speed in units of 1/8 pixel per tick. Path movements have a speed per step instead."""
        return u16(self.data, 0)

    def path(self):
        """Returns (loops, returns to start, goes back and forth, steps) of a path movement.

        A step is (speed, dx, dy, pause)."""
        steps = []
        for i in range(u16(self.data, 0)):
            speed, _, dx, dy, _, _, _, pause = struct.unpack_from("<BBhhhhhh", self.data, 10 + 14 * i)
            steps.append((speed, dx, dy, pause))
        return bool(self.data[6]), bool(self.data[7]), bool(self.data[8]), steps


@dataclass
class Object:
    handle: int
    kind: int
    name: str
    data: bytes
    opacity: float = 1
    blend: str = None  # "or" combines the bits of the object with the picture behind it
    obstacle: int = 0  # 1 blocks movement
    collision: int = 0
    size: tuple = None  # set for tiled backdrops
    image: int = None
    colour: tuple = None  # solid fill, instead of an image
    movement: Movement = None
    animations: dict = field(default_factory=dict)  # number -> {direction: Direction}
    paragraphs: list = field(default_factory=list)
    fade_in: tuple = None  # (effect, milliseconds)
    fade_out: tuple = None


@dataclass
class Instance:
    handle: int
    object: int
    x: int
    y: int
    parent_type: int
    parent: int


@dataclass
class Frame:
    name: str
    width: int
    height: int
    background: tuple
    flags: int
    instances: list
    events: bytes


@dataclass
class Sound:
    handle: int
    name: str
    data: bytes  # WAVEFORMATEX followed by the samples


@dataclass
class Music:
    handle: int
    name: str
    data: bytes


@dataclass
class App:
    name: str
    author: str
    objects: dict
    frames: list
    frame_handles: list  # handle -> position in frames
    images: dict
    sounds: dict
    music: list


def chunks(data, at=0):
    """Yields (id, contents) up to and excluding the end marker."""
    while at < len(data):
        kind, flags, size = struct.unpack_from("<HHI", data, at)
        if kind == _LAST:
            return
        raw = data[at + 8:at + 8 + size]
        yield kind, unpack(raw)[0] if flags & 1 else raw
        at += 8 + size
    raise ValueError("chunk list has no end marker")


def _find_app(exe):
    at = -1
    while (at := exe.find(b"PAME", at + 1)) >= 0:
        if u32(exe, at + 4) == 0x300:
            return exe[at:]
    raise ValueError("no Multimedia Fusion 1.5 application found")


def _animations(data, base):
    """Animation and direction tables hold offsets relative to themselves."""
    result = {}
    for number in range(u16(data, base + 2)):
        offset = u16(data, base + 4 + 2 * number)
        if not offset:
            continue
        table = base + offset
        directions = {}
        for d in range(32):
            offset = u16(data, table + 2 * d)
            if not offset:
                continue
            at = table + offset
            count = u16(data, at + 6)
            directions[d] = Direction(data[at], data[at + 1], u16(data, at + 2), u16(data, at + 4),
                                      list(struct.unpack_from(f"<{count}H", data, at + 8)))
        result[number] = directions
    return result


def _paragraphs(data):
    base = u16(data, 12)
    offsets = struct.unpack_from(f"<{u16(data, base + 8)}H", data, base + 10)
    # Each paragraph starts with a font, flags and a colour (10 bytes together).
    return [cstring(data[base + offset + 10:]).replace("\r\n", "\n").strip() for offset in offsets]


def _transition(data, pointer):
    """How an object appears or disappears, on top of its animations."""
    at = u32(data, pointer)
    if not at:
        return None
    return TRANSITIONS[data[at:at + 8]], u32(data, at + 8)


def _object(chunk_list):
    handle = kind = None
    name, data, opacity, blend = "", b"", 1, None
    for chunk, contents in chunk_list:
        if chunk == 0x4444:
            handle, kind = u16(contents, 0), u16(contents, 2)
            effect = u32(contents, 8) & 0xFFFF
            if effect == 1:  # semi-transparent, 128 is invisible
                opacity = 1 - u32(contents, 12) / 128
            elif effect == 5:
                blend = "or"
            elif effect:
                raise ValueError(f"object {handle}: unsupported drawing effect {effect}")
        elif chunk == 0x4445:
            name = cstring(contents).strip()
        elif chunk == 0x4446:
            data = contents
    obj = Object(handle, kind, name, data, opacity, blend)
    if kind == BACKDROP:
        obj.obstacle, obj.collision = u16(data, 4), u16(data, 6)
        obj.size = (u16(data, 8), u16(data, 10))
        if u16(data, 20) == 1:
            obj.colour = tuple(data[22:25])
        elif u16(data, 20) == 3:
            obj.image = u16(data, 22)
        else:
            raise ValueError(f"object {handle}: unsupported fill")
    elif kind == QUICK_BACKDROP:
        obj.obstacle, obj.collision, obj.image = u16(data, 4), u16(data, 6), u16(data, 8)
    elif kind == ACTIVE:
        movement, animations = u16(data, 4), u16(data, 6)
        if movement:
            obj.movement = Movement(u16(data, movement), u16(data, movement + 2), data[movement + 4] != 0,
                                    u32(data, movement + 8), data[movement + 12:animations])
        # An object without movement stores its animations in the movement's place.
        obj.animations = _animations(data, animations)
        obj.fade_in, obj.fade_out = _transition(data, 52), _transition(data, 56)
    elif kind == TEXT:
        obj.paragraphs = _paragraphs(data)
    return obj


def _objects(data):
    count, at, result = u32(data, 0), 4, {}
    for _ in range(count):
        parts = []
        while True:
            kind, flags, size = struct.unpack_from("<HHI", data, at)
            raw = data[at + 8:at + 8 + size]
            at += 8 + size
            if kind == _LAST:
                break
            parts.append((kind, unpack(raw)[0] if flags & 1 else raw))
        obj = _object(parts)
        result[obj.handle] = obj
    if at != len(data):
        raise ValueError("object list has unread data")
    return result


def _frame(data):
    name, header, instances, events = "", b"", [], b""
    for kind, contents in chunks(data):
        if kind == 0x3334:
            header = contents
        elif kind == 0x3335:
            name = cstring(contents)
        elif kind == 0x3338:
            instances = [Instance(*struct.unpack_from("<HHhhHH", contents, 4 + 12 * i))
                         for i in range(u32(contents, 0))]
        elif kind == 0x333D:
            events = contents
    return Frame(name, u16(header, 0), u16(header, 2), tuple(header[4:7]), u16(header, 8), instances, events)


def _bank(data):
    at = 4
    for _ in range(u32(data, 0)):
        handle = u32(data, at)
        contents, used = unpack(data, at + 4)
        at += 4 + used
        yield handle, contents
    if at != len(data):
        raise ValueError("resource bank has unread data")


def _image(handle, d):
    size, width, height, mode, flags = u32(d, 6), u16(d, 10), u16(d, 12), d[14], d[15]
    if mode != 6 or size != width * height * 2:
        raise ValueError(f"image {handle}: unsupported format (mode {mode}, flags {flags}, {size} bytes)")
    return Image(handle, width, height, (i16(d, 16), i16(d, 18)), (i16(d, 20), i16(d, 22)), d[24:24 + size])


def _sound(handle, d):
    length = u32(d, 18)
    return Sound(handle, cstring(d[22:22 + length]), d[22 + length:])


def _music(handle, d):
    return Music(handle, cstring(d[22:22 + u32(d, 18)]), d[d.index(b"MThd"):])


def load(path):
    with open(path, "rb") as f:
        data = _find_app(f.read())
    single, frames = {}, []
    for kind, contents in chunks(data, 16):
        if kind == 0x3333:
            frames.append(_frame(contents))
        else:
            single[kind] = contents
    return App(
        name=cstring(single[0x2224]),
        author=cstring(single[0x2225]),
        objects=_objects(single[0x2229]),
        frames=frames,
        frame_handles=list(struct.unpack(f"<{len(frames)}H", single[0x222B][:2 * len(frames)])),
        images={h: _image(h, d) for h, d in _bank(single[0x6666])},
        sounds={h: _sound(h, d) for h, d in _bank(single[0x6668])},
        music=[_music(h, d) for h, d in _bank(single[0x6669])],
    )
