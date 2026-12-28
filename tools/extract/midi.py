"""Works out how long a MIDI file plays."""

import struct


def _number(data, at):
    """Reads a variable-length number. Returns it and the position after it."""
    value = 0
    while True:
        value = value << 7 | data[at] & 127
        at += 1
        if data[at - 1] < 128:
            return value, at


def length(data):
    """Seconds from the start to the end of the longest track."""
    division = struct.unpack_from(">H", data, 12)[0]
    at, end, tempos = 14, 0, []
    while data[at:at + 4] == b"MTrk":
        p = at + 8
        at = p + struct.unpack_from(">I", data, at + 4)[0]
        tick = status = 0
        while p < at:
            delay, p = _number(data, p)
            tick += delay
            if data[p] & 128:
                status = data[p]
                p += 1
            if status == 0xFF:
                kind = data[p]
                size, p = _number(data, p + 1)
                if kind == 0x51:
                    tempos.append((tick, int.from_bytes(data[p:p + size], "big")))
                p += size
                if kind == 0x2F:
                    break
            elif status in (0xF0, 0xF7):
                size, p = _number(data, p)
                p += size
            else:
                p += 1 if status & 0xF0 in (0xC0, 0xD0) else 2
        end = max(end, tick)

    total, since, tempo = 0, 0, 500_000  # microseconds per beat until the file says otherwise
    for tick, new in sorted(tempos):
        total += (min(tick, end) - since) * tempo
        since, tempo = min(tick, end), new
    return (total + (end - since) * tempo) / division / 1e6
