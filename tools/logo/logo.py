#!/usr/bin/env python3
"""Draws the logo of Triumph Online.

Usage: logo.py UI_DIR
Writes logo.svg, and renders it to logo.png and logo-small.png. Needs rsvg-convert.
Every letter is drawn here from corners, so no font is needed.
"""
import subprocess
import sys

BOWL = [(28, 24), (50, 24), (56, 30), (56, 37), (50, 43), (28, 43)]
# width, then the outline and the holes
LETTERS = {
    "T": (86, [(0, 0), (86, 0), (82, 28), (57, 28), (57, 100), (29, 100), (29, 28), (4, 28)]),
    "R": (86, [(0, 0), (66, 0), (83, 16), (83, 48), (71, 60), (86, 100), (56, 100), (44, 66), (28, 66), (28, 100), (0, 100)], BOWL),
    "U": (83, [(0, 0), (28, 0), (28, 64), (36, 73), (47, 73), (55, 64), (55, 0), (83, 0), (83, 80), (63, 100), (20, 100), (0, 80)]),
    "M": (108, [(0, 0), (27, 0), (54, 38), (81, 0), (108, 0), (108, 100), (80, 100), (80, 46), (54, 80), (28, 46), (28, 100), (0, 100)]),
    "P": (83, [(0, 0), (66, 0), (83, 16), (83, 50), (66, 67), (28, 67), (28, 100), (0, 100)], BOWL),
    "H": (83, [(0, 0), (28, 0), (28, 36), (55, 36), (55, 0), (83, 0), (83, 100), (55, 100), (55, 63), (28, 63), (28, 100), (0, 100)]),
    "N": (83, [(0, 0), (27, 0), (55, 50), (55, 0), (83, 0), (83, 100), (56, 100), (28, 50), (28, 100), (0, 100)]),
    "L": (66, [(0, 0), (28, 0), (28, 74), (66, 74), (66, 100), (0, 100)]),
    "E": (69, [(0, 0), (69, 0), (69, 25), (28, 25), (28, 38), (61, 38), (61, 62), (28, 62), (28, 75), (69, 75), (69, 100), (0, 100)]),
    "I": (28, [(0, 0), (28, 0), (28, 100), (0, 100)]),
}
# The I of TRIUMPH is a bullet: the tip, the case and its rim.
TIP = [(1, 33), (3, 20), (8, 7), (15, -4), (22, 7), (27, 20), (29, 33)]
CASE = [(0, 33), (30, 33), (30, 86), (27, 89), (30, 92), (30, 100), (0, 100), (0, 92), (3, 89), (0, 86)]
SHINE = [(6, 36), (11, 36), (11, 85), (6, 85)]


def path(polygons, place):
    """Joins polygons to a path. Edges are split so that they follow the curve of the word."""
    out = []
    for p in polygons:
        points = []
        for (x0, y0), (x1, y1) in zip(p, p[1:] + p[:1]):
            points += [place(x0 + (x1 - x0) * i / 10, y0 + (y1 - y0) * i / 10) for i in range(10)]
        out.append("M" + "L".join(f"{x:.1f} {y:.1f}" for x, y in points) + "Z")
    return "".join(out)


def triumph(x, y):
    """The word is higher at both ends and leans forward."""
    u = (x - 300) / 300
    y = 330 - (100 - y) * (1.95 + 0.62 * u * u) - 10 * (1 - u * u)
    return 118 + x * 1.62 + (330 - y) * 0.13, y


def online(x, y):
    return 405 + x * 0.95 + (100 - y) * 0.13, 372 + y * 0.72


def word(letters, gap, place):
    x, out = 0, []
    for c in letters:
        width, *polygons = LETTERS[c]
        out.append(path(polygons, lambda a, b, x=x: place(x + a, b)))
        x += width + gap
    return out


def draw():
    gap, x = 9, 0
    hot, tip, case, shine = [], "", "", ""
    for c in "TRIUMPH":
        def place(a, b, x=x):
            return triumph(x + a, b)
        if c == "I":
            tip, case, shine = path([TIP], place), path([CASE], place), path([SHINE], place)
            x += 30 + gap
        else:
            hot.append(path(LETTERS[c][1:], place))
            x += LETTERS[c][0] + gap
    hot = "".join(hot)
    whole = hot + tip + case
    cool = "".join(word("NLINE", 14, lambda a, b: online(a + 106, b)))
    ox, oy = online(46, 50)
    sight = f'<circle cx="{ox:.1f}" cy="{oy:.1f}" r="29"/>' + "".join(
        f'<path d="M{ox + 13 * dx:.1f} {oy + 13 * dy:.1f}L{ox + 45 * dx:.1f} {oy + 45 * dy:.1f}"/>'
        for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)))
    depth = "".join(f'<path d="{whole}" transform="translate({-i * 0.35:.1f} {i})"/>' for i in range(0, 23, 2))
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="112 48 1056 432">
<defs>
<linearGradient id="hot" gradientUnits="userSpaceOnUse" x1="0" y1="70" x2="0" y2="330">
<stop offset="0" stop-color="#fffbd0"/><stop offset=".3" stop-color="#ffdc4a"/><stop offset=".56" stop-color="#ffa81c"/>
<stop offset=".57" stop-color="#f0700f"/><stop offset="1" stop-color="#ffc02e"/></linearGradient>
<linearGradient id="brass" gradientUnits="objectBoundingBox" x1="0" y1="0" x2="1" y2="0">
<stop offset="0" stop-color="#8a5a12"/><stop offset=".3" stop-color="#ffe9a0"/><stop offset=".6" stop-color="#d99a2b"/><stop offset="1" stop-color="#6e430b"/></linearGradient>
<linearGradient id="copper" gradientUnits="objectBoundingBox" x1="0" y1="0" x2="1" y2="0">
<stop offset="0" stop-color="#7c1d10"/><stop offset=".35" stop-color="#ff9a78"/><stop offset=".65" stop-color="#d8402a"/><stop offset="1" stop-color="#64130b"/></linearGradient>
<linearGradient id="cool" gradientUnits="userSpaceOnUse" x1="0" y1="372" x2="0" y2="446">
<stop offset="0" stop-color="#ffffff"/><stop offset=".5" stop-color="#a9e6dc"/><stop offset="1" stop-color="#3f9c93"/></linearGradient>
<linearGradient id="plate" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#2c5f5c"/><stop offset="1" stop-color="#0d2526"/></linearGradient>
<clipPath id="inside"><path clip-rule="evenodd" d="{hot}"/></clipPath>
</defs>
<path d="M362 352L950 352L908 466L320 466Z" fill="url(#plate)" stroke="#000" stroke-width="12" stroke-linejoin="round"/>
<path d="M372 361L934 361L931 368L369 368Z" fill="#7fc9be" opacity=".55"/>
<g fill="#000" stroke="#000" stroke-width="24" stroke-linejoin="round">{depth}</g>
<g fill="#6d150c">{depth}</g>
<path d="{whole}" fill="#000" stroke="#000" stroke-width="9" stroke-linejoin="round"/>
<path d="{hot}" fill="url(#hot)" fill-rule="evenodd"/>
<path d="{hot}" fill="none" stroke="#fff" stroke-opacity=".75" stroke-width="7" clip-path="url(#inside)"/>
<path d="{case}" fill="url(#brass)"/><path d="{tip}" fill="url(#copper)"/><path d="{shine}" fill="#fff" opacity=".55"/>
<path d="{cool}" fill="#000" stroke="#000" stroke-width="13" stroke-linejoin="round"/>
<path d="{cool}" fill="url(#cool)"/>
<g fill="none" stroke="#000" stroke-width="22" stroke-linecap="round">{sight}</g>
<g fill="none" stroke="#ff4a2e" stroke-width="10">{sight}</g>
<circle cx="{ox:.1f}" cy="{oy:.1f}" r="4.5" fill="#fff"/>
</svg>
'''


def main():
    out = sys.argv[1]
    with open(f"{out}/logo.svg", "w", encoding="utf-8") as f:
        f.write(draw())
    for name, width in (("logo", 500), ("logo-small", 150)):
        subprocess.run(["rsvg-convert", "-w", str(width), "-o", f"{out}/{name}.png", f"{out}/logo.svg"], check=True)


if __name__ == "__main__":
    main()
