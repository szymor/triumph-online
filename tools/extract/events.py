"""Turns the original's compiled event rules into readable text."""

import struct
from dataclasses import dataclass

from fusion import cstring, i16, u16, u32

SYSTEM, SOUND, STORYBOARD, TIMER, CREATE, MOUSE, PLAYER = -1, -2, -3, -4, -5, -6, -7
DIRECTION_CALCULATOR, INI, PICTURE, CLOCK = 33, 35, 36, 32

# Codes for conditions, by (object type, number). Negative types are built in.
CONDITIONS = {
    (SYSTEM, -1): "always",
    (SYSTEM, -6): "run once",
    (SYSTEM, -7): "only once while true",
    (SYSTEM, -8): "global value",
    (SYSTEM, -10): "group start",
    (SYSTEM, -11): "group end",
    (STORYBOARD, -1): "start of frame",
    (TIMER, -1): "timer is after",
    (TIMER, -2): "timer is before",
    (TIMER, -3): "timer equals",
    (TIMER, -4): "every",
    (MOUSE, -1): "key pressed",
    (MOUSE, -2): "key held",
    (MOUSE, -3): "mouse is in zone",
    (MOUSE, -4): "mouse is over",
    (MOUSE, -6): "clicked in zone",
    (MOUSE, -7): "clicked on",
    (MOUSE, -8): "mouse button held",
    (MOUSE, -9): "any key pressed",
    (PLAYER, -4): "control pressed",
    (PLAYER, -6): "control held",
}
OBJECT_CONDITIONS = {
    -1: "animation frame",
    -2: "animation finished",
    -3: "animation is playing",
    -4: "is overlapping",
    -7: "is stopped",
    -9: "is inside the play area",
    -10: "is outside the play area",
    -11: "enters the play area",
    -12: "leaves the play area",
    -13: "collides with the background",
    -14: "collides with",
    -15: "speed",
    -16: "y position",
    -17: "x position",
    -21: "finished its path",
    -23: "is overlapping a backdrop",
    -24: "flag is off",
    -25: "flag is on",
    -27: "value",
    -29: "is visible",
    -30: "number in zone",
    -32: "number of objects",
    -33: "none left",
    -34: "pick one at random",
    -49: "counter",
    -51: "answer is",
}
ACTIONS = {
    (SYSTEM, 0): "do nothing",
    (SYSTEM, 3): "set global value",
    (SYSTEM, 4): "subtract from global value",
    (SYSTEM, 6): "activate group",
    (SYSTEM, 7): "deactivate group",
    (SOUND, 0): "play sound",
    (SOUND, 1): "stop sounds",
    (SOUND, 2): "play music",
    (SOUND, 3): "stop music",
    (SOUND, 5): "loop music",
    (STORYBOARD, 0): "next frame",
    (STORYBOARD, 1): "previous frame",
    (STORYBOARD, 2): "jump to frame",
    (STORYBOARD, 4): "end application",
    (STORYBOARD, 7): "centre display at",
    (CREATE, 0): "create",
    (MOUSE, 0): "hide mouse pointer",
    (MOUSE, 1): "show mouse pointer",
    (PLAYER, 0): "set score",
    (PLAYER, 3): "restore controls",
    (PLAYER, 4): "add to score",
    (PLAYER, 8): "set control type",
    (PLAYER, 9): "set control key",
    (TIMER, 0): "set timer",
}
OBJECT_ACTIONS = {
    1: "set position",
    3: "set y position",
    4: "stop",
    5: "start",
    6: "set speed",
    7: "set maximum speed",
    9: "bounce",
    10: "wrap around the play area",
    17: "set animation",
    20: "restore animation",
    23: "set direction",
    24: "destroy",
    26: "hide",
    27: "show",
    28: "flash",
    31: "set value",
    32: "add to value",
    33: "subtract from value",
    35: "turn on flag",
    36: "turn off flag",
    48: "set counter",
    49: "add to counter",
    50: "subtract from counter",
}
# Numbers from 48 up depend on the object type.
TYPED_ACTIONS = {
    (2, 49): "bring to front",
    (2, 50): "send to back",
    (3, 52): "show paragraph",
    (DIRECTION_CALCULATOR, 50): "turn",
    # The names below are inferred from how the rules use them.
    (CLOCK, 56): "reset clock",
    (CLOCK, 57): "start clock",
    (CLOCK, 58): "stop clock",
    (INI, 48): "use section",
    (INI, 49): "use key",
    (INI, 50): "write value",
    (INI, 54): "use file",
    (PICTURE, 50): "set centre",
    (PICTURE, 51): "set size",
    (PICTURE, 52): "set angle",
}
OBJECT_VALUES = {
    1: "y",
    2: "animation frame",
    3: "speed",
    6: "direction",
    11: "x",
    12: "id",
    13: "flag",
    15: "count",
    16: "value",
    48: "counter value",
    51: "width",
    52: "height",
    57: "angle",
}
OPERATORS = {2: "+", 4: "-", 6: "*", 8: "/", 10: "mod"}
COMPARISONS = ("=", "<>", "<=", "<", ">=", ">")
CONTROLS = ((1, "up"), (2, "down"), (4, "left"), (8, "right"), (16, "button 1"), (32, "button 2"))


@dataclass
class Item:
    """One condition or action."""
    kind: int
    number: int
    object: int
    negated: bool
    params: list  # (code, data)


@dataclass
class Rule:
    conditions: list
    actions: list


def _item(data, header):
    kind, number, obj = struct.unpack_from("<bbH", data, 2)
    # Bit 0 of the second flag byte inverts a condition.
    negated = header == 14 and data[9] & 1 == 1
    params, at = [], header
    for _ in range(data[10]):
        size, code = u16(data, at), u16(data, at + 2)
        params.append((code, data[at + 4:at + size]))
        at += size
    if at != len(data):
        raise ValueError("rule item has unread data")
    return Item(kind, number, obj, negated, params)


def rules(events):
    """Parses the event data of one frame."""
    result = []
    at = events.find(b"ERev")
    while events[at:at + 4] == b"ERev":
        end = at + 8 + u32(events, at + 4)
        at += 8
        while at < end:
            size = abs(i16(events, at))
            n_conditions, n_actions = events[at + 2], events[at + 3]
            q, items = at + 14, []
            for i in range(n_conditions + n_actions):
                length = u16(events, q)
                items.append(_item(events[q:q + length], 14 if i < n_conditions else 12))
                q += length
            if q != at + size:
                raise ValueError("rule has unread data")
            result.append(Rule(items[:n_conditions], items[n_conditions:]))
            at = q
    if events[at:at + 4] != b"<<ER":
        raise ValueError("event data has no end marker")
    return result


class Printer:
    def __init__(self, app):
        self.app = app

    def name(self, handle):
        obj = self.app.objects.get(handle)
        return f"[{obj.name}]" if obj else f"[object {handle}]"

    def expression(self, data):
        out, at = [], 0
        while at + 4 <= len(data):
            kind, number = struct.unpack_from("<bB", data, at)
            size = u16(data, at + 2)
            if kind == 0 and number == 0:
                break
            body = data[at + 4:at + size]
            if kind == 0:
                out.append(OPERATORS.get(number, f"op{number}"))
            elif kind == SYSTEM:
                if number == 255:
                    out.append("(")
                elif number == 254:
                    out.append(")")
                elif number == 253:
                    out.append(",")
                elif number == 0:
                    out.append(str(struct.unpack("<i", body)[0]))
                elif number == 1:
                    out.append("random(")
                elif number == 4:
                    out.append("text(")
                elif number == 3:
                    out.append(repr(cstring(body)))
                elif number == 24:
                    out.append(f"global value {u16(body, 4)}")
                else:
                    out.append(f"system{number}({body.hex()}")
            elif kind == PLAYER:
                out.append(f"score of player {u16(body, 0) + 1}" if number == 0 else f"player{number}({body.hex()})")
            elif kind == STORYBOARD and number == 8:
                out.append("this frame's number")
            elif kind > 0:
                label = OBJECT_VALUES.get(number, f"expr{number}")
                extra = f" {u16(body, 4)}" if len(body) > 4 else ""
                out.append(f"{self.name(u16(body, 0))}.{label}{extra}")
            else:
                out.append(f"expr{kind},{number}({body.hex()})")
            at += size
        return " ".join(out).replace("( ", "(").replace(" )", ")").replace(" ,", ",")

    def position(self, data):
        # Parent object, flags, x, y, slope, angle, directions, instance fields.
        parent, flags, x, y = struct.unpack_from("<HHhh", data, 0)
        if parent == 0xFFFF:
            return f"({x}, {y})"
        relation = (" (action point)" if flags & 2 else "") + (" (same direction)" if flags & 4 else "")
        return f"({x:+d}, {y:+d}) from {self.name(parent)}{relation}"

    def param(self, code, data):
        if code == 1:
            return self.name(u16(data, 2))
        if code == 2:
            return f"{u32(data, 0) / 1000:g} s"
        if code == 13:
            return f"{u32(data, 0) / 1000:g} s"
        if code in (6, 7):
            return f"'{cstring(data[4:])}'" if code == 6 else f"'{cstring(data[4:])}'"
        if code == 9:
            return f"{self.name(u16(data, 24))} at {self.position(data)}"
        if code == 10:
            return f"'{cstring(data[2:])}' ({u16(data, 0)})"
        if code in (3, 32):
            return ""
        if code == 31:
            return str(u16(data, 0) + 1)
        if code in (14, 44):
            return f"key {u16(data, 0):#x}"
        if code == 16:
            return self.position(data)
        if code == 17:
            held = u16(data, 0)
            return "+".join(n for bit, n in CONTROLS if held & bit) or "nothing"
        if code == 19:
            return "zone ({}, {})-({}, {})".format(*struct.unpack_from("<4h", data))
        if code in (15, 22, 28, 45):
            return self.expression(data[2:])
        if code == 23:
            return f"{COMPARISONS[u16(data, 0)]} {self.expression(data[2:])}"
        if code == 26:
            return f"'{self.app.frames[self.app.frame_handles[u16(data, 0)]].name}'"
        if code == 29:
            return "directions " + ",".join(str(i) for i in range(32) if u32(data, 0) >> i & 1)
        if code == 38:
            return f"group {u16(data, 2)} '{cstring(data[4:])}'" + (" (starts off)" if u16(data, 0) & 1 else "")
        if code == 39:
            return f"group {u16(data, 4)}"
        if code in (49, 50):
            return f"#{u16(data, 0)}"
        return f"<{code}:{data.hex()}>"

    def item(self, item, names, typed, object_names):
        key = (item.kind, item.number)
        text = names.get(key) or typed.get(key)
        subject = ""
        if text is None and item.kind > 0:
            subject = self.name(item.object) + " "
            text = object_names.get(item.number) if item.number < 48 or item.kind == 7 or item.kind < 0 else None
        elif item.kind > 0:
            subject = self.name(item.object) + " "
        if item.kind == PLAYER:
            subject = f"player {item.object + 1}: "
        if text is None:
            text = f"?{item.kind},{item.number}"
        params = " ".join(self.param(c, d) for c, d in item.params)
        return ("not " if item.negated else "") + f"{subject}{text} {params}".rstrip()

    def frame(self, frame):
        lines, depth = [], 0
        for number, rule in enumerate(rules(frame.events)):
            first = rule.conditions[0]
            if (first.kind, first.number) == (SYSTEM, -11):
                depth -= 1
                continue
            pad = "    " * depth
            lines.append(pad + f"{number}: " + "\n".join(
                (pad + "   & " if i else "") + self.item(c, CONDITIONS, {}, OBJECT_CONDITIONS)
                for i, c in enumerate(rule.conditions)))
            for a in rule.actions:
                lines.append(pad + "      > " + self.item(a, ACTIONS, TYPED_ACTIONS, OBJECT_ACTIONS))
            if (first.kind, first.number) == (SYSTEM, -10):
                depth += 1
        return "\n".join(lines)
