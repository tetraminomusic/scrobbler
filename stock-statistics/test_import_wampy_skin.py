"""Synthetic Wampy format and memory-bound import regression tests."""

import json
from pathlib import Path
import struct
import tempfile
import unittest
from PIL import Image
from import_wampy_skin import convert, texture


def pkm(path, width, height):
    padded_w = (width + 3) // 4 * 4
    padded_h = (height + 3) // 4 * 4
    path.write_bytes(b"PKM 10" + struct.pack(">5H", 0, padded_w, padded_h, width, height) + bytes(padded_w * padded_h // 2))


class ImportTests(unittest.TestCase):
    def test_pkm_atlas_and_bounds(self):
        import texture2ddecoder  # required only for this test and PKM import
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            tape, reel = root / "tape", root / "reel"
            tape.mkdir(); reel.mkdir()
            pkm(tape / "tape.pkm", 800, 480)
            pkm(reel / "atlas.pkm", 4096, 4096)
            (tape / "config.txt").write_text("reelx: 78\nreely: 55\nartistx: 98\nartisty: 65\ntitlex: 98\ntitley: 100\ntextcolor: #ffffff\n")
            (reel / "atlas.txt").write_text("".join(f"{i % 6 * 632} {i // 6 * 317} 632 317\n" for i in range(72)))
            out = root / "custom-1"
            manifest = convert(tape, reel, out)
            self.assertEqual(manifest["frameCount"], 72)
            self.assertEqual((manifest["reelX"], manifest["reelY"], manifest["reelWidth"], manifest["reelHeight"]), (78, 55, 632, 317))
            with Image.open(out / "reels.jpg") as sheet:
                self.assertLessEqual(sheet.width * sheet.height, 1_000_000)
                self.assertEqual(sheet.width, manifest["columns"] * manifest["frameWidth"])
            self.assertEqual(json.loads((out / "skin.json").read_text()), manifest)
            with self.assertRaises(FileExistsError):
                convert(tape, reel, out)
            pak = tape / "tape.pkm"
            pak.write_bytes(pak.read_bytes()[:-8])
            with self.assertRaises(ValueError):
                texture(pak)

    def test_jpeg_frame_order(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            tape, reel = root / "tape", root / "reel"
            tape.mkdir(); reel.mkdir()
            Image.new("RGB", (800, 480), "gray").save(tape / "tape.jpg")
            for number, color in [(1, "red"), (2, "green"), (10, "blue")]:
                Image.new("RGB", (80, 50), color).save(reel / f"{number}.jpg")
            out = root / "custom-2"
            data = convert(tape, reel, out)
            self.assertEqual(data["frameCount"], 3)
            with Image.open(out / "reels.jpg") as sheet:
                for index, channel in enumerate((0, 1, 2)):
                    color = sheet.getpixel((index % data["columns"] * 80 + 40, index // data["columns"] * 50 + 25))
                    self.assertEqual(max(range(3), key=lambda k: color[k]), channel)


if __name__ == "__main__":
    unittest.main()
