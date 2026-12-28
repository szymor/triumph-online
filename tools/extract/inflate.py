"""Decompression for Clickteam Multimedia Fusion 1.5 data.

The format is DEFLATE with three changes:

- The block header is a 3-bit type (7 is stored, 5 is fixed codes, 6 is
  dynamic codes) followed by the final-block bit.
- Stored blocks have no inverted copy of their length.
- The lengths of the code-length codes come in the order 18, 17, 16, 0, 1, ...
"""

_LENGTH_BASE = (3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 15, 17, 19, 23, 27, 31, 35, 43, 51, 59, 67, 83, 99, 115, 131, 163, 195, 227, 258)
_LENGTH_BITS = (0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 0)
_DIST_BASE = (1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97, 129, 193, 257, 385, 513, 769, 1025, 1537, 2049, 3073, 4097, 6145, 8193, 12289, 16385, 24577)
_DIST_BITS = (0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13)
_CODE_ORDER = (18, 17, 16, *range(16))


def _table(lengths):
    """Returns (bits, table): table[next bits] = (code length, symbol)."""
    bits = max(max(lengths), 1)
    table = [None] * (1 << bits)
    code = 0
    for length in range(1, bits + 1):
        for symbol, n in enumerate(lengths):
            if n != length:
                continue
            reverse = int(format(code, f"0{length}b")[::-1], 2)
            for i in range(reverse, 1 << bits, 1 << length):
                table[i] = (length, symbol)
            code += 1
        code <<= 1
    return bits, table


_FIXED = (_table([8] * 144 + [9] * 112 + [7] * 24 + [8] * 8), _table([5] * 32))


def inflate(data, start=0):
    """Decompresses the stream at data[start:]. Returns (output, bytes used)."""
    pos, hold, count = start, 0, 0
    out = bytearray()

    def need(n):
        nonlocal pos, hold, count
        while count < n:
            hold |= (data[pos] if pos < len(data) else 0) << count
            pos += 1
            count += 8

    def take(n):
        nonlocal hold, count
        need(n)
        value = hold & ((1 << n) - 1)
        hold >>= n
        count -= n
        return value

    def symbol(tree):
        nonlocal hold, count
        need(tree[0])
        entry = tree[1][hold & ((1 << tree[0]) - 1)]
        if entry is None:
            raise ValueError("bad code in compressed data")
        hold >>= entry[0]
        count -= entry[0]
        return entry[1]

    final = 0
    while not final:
        if pos > len(data) + 8:
            raise ValueError("compressed data is truncated")
        kind = take(3)
        final = take(1)
        if kind == 7:
            pos -= count // 8
            hold = count = 0
            size = int.from_bytes(data[pos:pos + 2], "little")
            pos += 2
            out += data[pos:pos + size]
            pos += size
            continue
        if kind == 5:
            literals, distances = _FIXED
        elif kind == 6:
            n_literals, n_distances, n_codes = take(5) + 257, take(5) + 1, take(4) + 4
            lengths = [0] * 19
            for i in range(n_codes):
                lengths[_CODE_ORDER[i]] = take(3)
            codes = _table(lengths)
            lengths = []
            while len(lengths) < n_literals + n_distances:
                s = symbol(codes)
                if s < 16:
                    lengths.append(s)
                elif s == 16:
                    lengths += lengths[-1:] * (3 + take(2))
                elif s == 17:
                    lengths += [0] * (3 + take(3))
                else:
                    lengths += [0] * (11 + take(7))
            literals = _table(lengths[:n_literals])
            distances = _table(lengths[n_literals:])
        else:
            raise ValueError(f"unknown block type {kind}")
        while (s := symbol(literals)) != 256:
            if s < 256:
                out.append(s)
                continue
            length = _LENGTH_BASE[s - 257] + take(_LENGTH_BITS[s - 257])
            s = symbol(distances)
            distance = _DIST_BASE[s] + take(_DIST_BITS[s])
            if distance > len(out):
                raise ValueError("bad distance in compressed data")
            if distance >= length:
                at = len(out) - distance
                out += out[at:at + length]
            else:
                for _ in range(length):
                    out.append(out[-distance])
    return bytes(out), pos - count // 8 - start


def unpack(data, start=0):
    """Decompresses a block that begins with its u32 size. Returns (output, bytes used)."""
    size = int.from_bytes(data[start:start + 4], "little")
    out, used = inflate(data, start + 4)
    if len(out) != size:
        raise ValueError(f"expected {size} bytes, got {len(out)}")
    return out, used + 4
