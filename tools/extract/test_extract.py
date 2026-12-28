"""Run with: python3 -m unittest discover tools/extract"""

import pathlib
import struct
import unittest

import events
import fusion
import midi
from export import PAGE, pack
from inflate import unpack

ORIGINAL = pathlib.Path(__file__).parents[2] / "WAR2099v23/2099_23.exe"


class InflateTest(unittest.TestCase):
    def test_stored_block(self):
        # Three bits of block type (7), the final bit, padding, then a two-byte length.
        data = struct.pack("<I", 5) + bytes([0b1111]) + struct.pack("<H", 5) + b"hello"
        self.assertEqual(unpack(data, 0), (b"hello", len(data)))


class MidiTest(unittest.TestCase):
    def test_length(self):
        # One beat at the default 120 per minute, a system message, then two beats at 60 per minute.
        events = bytes([96, 0xF0, 2, 1, 0xF7, 0, 0xFF, 0x51, 3]) + (1_000_000).to_bytes(3, "big")
        events += bytes([0, 0x90, 60, 100, 0x81, 0x40, 60, 0, 0, 0xFF, 0x2F, 0])
        data = b"MThd" + struct.pack(">IHHH", 6, 0, 1, 96) + b"MTrk" + struct.pack(">I", len(events)) + events
        self.assertAlmostEqual(midi.length(data), 2.5)


class PackTest(unittest.TestCase):
    def test_images_do_not_overlap(self):
        sizes = {n: (100 + 37 * n % 900, 50 + 91 * n % 700) for n in range(60)}
        places, heights = pack(sizes)
        boxes = [(p, x, y, x + sizes[n][0], y + sizes[n][1]) for n, (p, x, y) in places.items()]
        for i, a in enumerate(boxes):
            self.assertLessEqual(a[3], PAGE)
            self.assertLessEqual(a[4], heights[a[0]])
            for b in boxes[:i]:
                apart = a[0] != b[0] or a[3] <= b[1] or b[3] <= a[1] or a[4] <= b[2] or b[4] <= a[2]
                self.assertTrue(apart, (a, b))


@unittest.skipUnless(ORIGINAL.exists(), "needs the original game")
class OriginalTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.app = fusion.load(ORIGINAL)

    def test_everything_is_read(self):
        self.assertEqual((len(self.app.frames), len(self.app.images), len(self.app.sounds), len(self.app.music)),
                         (26, 995, 62, 14))

    def test_dying_units_fade_out(self):
        fades = {o.name: o.fade_out for o in self.app.objects.values() if o.fade_out}
        self.assertEqual(fades["Krate Ground Bug"], ("burn", 450))
        self.assertEqual(fades["Tank"], ("fade", 1010))
        self.assertNotIn("Troop", fades)

    def test_every_rule_has_a_readable_name(self):
        printer = events.Printer(self.app)
        for frame in self.app.frames:
            self.assertNotRegex(printer.frame(frame), r"\?-?\d+,\d")


if __name__ == "__main__":
    unittest.main()
