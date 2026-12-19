"""Convert locally supplied Wampy cassette textures to a bounded Qt atlas.

The tape/atlas layout is adapted from unknown321/wampy's cassette.cpp,
tape.cpp and atlas_config.py. Source pixels are provided by the caller.
"""

import argparse
import json
from math import ceil, sqrt
from pathlib import Path
import re
import struct
import tempfile

from PIL import Image

MAX_TEXTURE = 4096
MAX_PIXELS = 1_000_000
MAX_FRAMES = 120
RESAMPLE = Image.Resampling.LANCZOS


def texture(path):
    if path.stat().st_size > 32 << 20:
        raise ValueError(f"Texture is too large: {path.name}")
    if path.suffix.lower() == ".pkm":
        data = path.read_bytes()
        if len(data) < 16 or data[:6] != b"PKM 10":
            raise ValueError("Expected an ETC1 PKM 1.0 file")
        kind, padded_w, padded_h, width, height = struct.unpack_from(">5H", data, 6)
        if (kind != 0 or not 1 <= width <= MAX_TEXTURE or not 1 <= height <= MAX_TEXTURE or
                padded_w != (width + 3) // 4 * 4 or padded_h != (height + 3) // 4 * 4 or
                len(data) != 16 + padded_w * padded_h // 2):
            raise ValueError("Invalid ETC1 dimensions or payload")
        try:
            from texture2ddecoder import decode_etc1
        except ImportError as exc:
            raise RuntimeError("PKM import requires texture2ddecoder (pip install texture2ddecoder)") from exc
        raw = decode_etc1(data[16:], padded_w, padded_h)
        return Image.frombytes("RGBA", (padded_w, padded_h), raw, "raw", "BGRA").crop((0, 0, width, height)).convert("RGB")
    with Image.open(path) as image:
        if not 1 <= image.width <= MAX_TEXTURE or not 1 <= image.height <= MAX_TEXTURE:
            raise ValueError("Image dimensions exceed the texture limit")
        return image.convert("RGB")


def settings(folder):
    path = folder / "config.txt"
    if not path.is_file():
        return {}
    if path.stat().st_size > 16_384:
        raise ValueError("Skin config is too large")
    values = {}
    for line in path.read_text(encoding="utf-8-sig", errors="replace").splitlines():
        if line.strip() and not line.lstrip().startswith("#") and ":" in line:
            key, value = line.split(":", 1)
            values[key.strip()] = value.strip()
    return values


def bounded(value, minimum, maximum, name):
    number = float(value)
    if not minimum <= number <= maximum:
        raise ValueError(f"{name} out of range")
    return round(number)


def tape_texture(folder):
    if (folder / "tape.pkm").is_file():
        path = folder / "tape.pkm"
    else:
        images = sorted(p for p in folder.iterdir() if p.suffix.lower() in (".jpg", ".jpeg", ".png"))
        if not images:
            raise ValueError("Tape folder needs tape.pkm or a JPEG/PNG")
        path = images[0]
    image = texture(path)
    if image.size != (800, 480):
        raise ValueError(f"Tape texture must use Wampy's 800x480 canvas, got {image.size}")
    return image


def reel_frames(folder):
    coords = folder / "atlas.txt"
    atlas = next((p for p in (folder / "atlas.pkm", folder / "atlas.png", folder / "atlas.jpg") if p.is_file()), None)
    if atlas is not None and coords.is_file():
        if coords.stat().st_size > 16_384:
            raise ValueError("Atlas coordinates file is too large")
        source = texture(atlas)
        boxes = []
        for line in coords.read_text(encoding="utf-8-sig").splitlines():
            if not line.strip() or line.lstrip().startswith("#"):
                continue
            x, y, width, height = map(int, line.split())
            if x < 0 or y < 0 or width <= 0 or height <= 0 or x + width > source.width or y + height > source.height:
                raise ValueError("Reel atlas frame is outside its texture")
            boxes.append((x, y, x + width, y + height))
        if not 1 <= len(boxes) <= MAX_FRAMES:
            raise ValueError("Unsupported reel frame count")
        size = (boxes[0][2] - boxes[0][0], boxes[0][3] - boxes[0][1])
        if any((box[2] - box[0], box[3] - box[1]) != size for box in boxes):
            raise ValueError("Reel frames must all use the same dimensions")
        return len(boxes), size, lambda index: source.crop(boxes[index])
    images = sorted((p for p in folder.iterdir() if p.suffix.lower() in (".jpg", ".jpeg", ".png")),
                    key=lambda p: [int(part) if part.isdigit() else part.casefold() for part in re.split(r"(\d+)", p.name)])
    if not 1 <= len(images) <= MAX_FRAMES:
        raise ValueError("Reel folder needs a PKM atlas or 1–120 images")
    size = texture(images[0]).size
    def get_frame(index):
        frame = texture(images[index])
        if frame.size != size:
            raise ValueError("Reel frames must all use the same dimensions")
        return frame
    return len(images), size, get_frame


def compact_atlas(count, size, get_frame):
    width, height = size
    columns = max(1, min(count, round(sqrt(count * height / width))))
    rows = ceil(count / columns)
    scale = min(1, sqrt(MAX_PIXELS / (columns * rows * width * height)),
                2048 / (columns * width), 2048 / (rows * height))
    frame_w, frame_h = max(1, int(width * scale)), max(1, int(height * scale))
    if columns * frame_w > 2048 or rows * frame_h > 2048 or columns * frame_w * rows * frame_h > MAX_PIXELS:
        raise ValueError("Unable to pack reel frames within the memory budget")
    atlas = Image.new("RGB", (columns * frame_w, rows * frame_h))
    for index in range(count):
        frame = get_frame(index).resize((frame_w, frame_h), RESAMPLE)
        atlas.paste(frame, ((index % columns) * frame_w, (index // columns) * frame_h))
    return atlas, columns, frame_w, frame_h


def convert(tape_dir, reel_dir, output):
    tape = tape_texture(tape_dir)
    config = settings(tape_dir)
    count, (reel_width, reel_height), get_frame = reel_frames(reel_dir)
    reel_x = bounded(config.get("reelx", 134), 0, 799, "reelx")
    reel_y = bounded(config.get("reely", 160), 0, 479, "reely")
    if reel_x + reel_width > 800 or reel_y + reel_height > 480:
        raise ValueError("Reel overlay extends beyond the tape canvas")
    atlas, columns, width, height = compact_atlas(count, (reel_width, reel_height), get_frame)
    color = config.get("textcolor", "#000000")
    if not re.fullmatch(r"#[0-9a-fA-F]{6}", color):
        raise ValueError("Invalid textcolor")
    def label(name, x, y, default):
        value = config.get(name + "format", default)
        if len(value) > 160:
            raise ValueError("Text format too long")
        position_x = bounded(config.get(name + "x", x), -800, 800, name + "x")
        position_y = bounded(config.get(name + "y", y), -480, 480, name + "y")
        return {"x": max(-1, position_x), "y": max(-1, position_y), "format": value}
    duration = config.get("durationformat", "%1$02d:%2$02d")
    if len(duration) > 40 or "%" in re.sub(r"%[123]\$0?[1-4]?d", "", duration):
        raise ValueError("Unsupported durationformat")
    metadata = {"version": 1, "frameCount": count, "columns": columns, "frameWidth": width, "frameHeight": height,
                "reelX": reel_x, "reelY": reel_y, "reelWidth": reel_width, "reelHeight": reel_height,
                "delayMS": max(40, bounded(settings(reel_dir).get("delayMS", 55), 1, 1000, "delayMS")),
                "textColor": color, "titleWidth": bounded(config.get("titlewidth", 600), 1, 800, "titlewidth"),
                "artist": label("artist", 83, 82, "$ARTIST"), "title": label("title", 83, 117, "$TITLE"),
                "album": label("album", -1, -1, "$ALBUM"), "durationFormat": duration}
    if output.exists():
        raise FileExistsError(f"Output already exists: {output}")
    output.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="cassette-skin-", dir=output.parent) as temp:
        stage = Path(temp) / "skin"
        stage.mkdir()
        tape.save(stage / "tape.jpg", quality=94, subsampling=0, progressive=False)
        atlas.save(stage / "reels.jpg", quality=91, subsampling=0, progressive=False)
        (stage / "skin.json").write_text(json.dumps(metadata, ensure_ascii=False), encoding="utf-8")
        stage.rename(output)
    return metadata


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("tape", type=Path, help="Wampy tape folder containing config.txt and its texture")
    parser.add_argument("reel", type=Path, help="Corresponding Wampy reel folder")
    parser.add_argument("output", type=Path, help="New folder (custom-1, custom-2 or custom-3)")
    args = parser.parse_args()
    result = convert(args.tape, args.reel, args.output)
    print(f"Converted {result['frameCount']} frames; reel atlas {result['frameWidth']}x{result['frameHeight']} per frame.")


if __name__ == "__main__":
    main()
