"""Build the NW-A55 1.02 Summary installer and pin its payloads in the updater."""

import argparse
import gzip
import hashlib
import io
from pathlib import Path
import shutil
import struct
import subprocess
import tarfile
import zipfile

from build_resources import RUNTIME, build, substitute

SOURCE = Path(__file__).resolve().parent
BOOTSTRAP_HASH = "29b4a931c1e8c012e7c3e7e18920cb3e4a5e187c61d1616d4b58e59d4fe2529e"
NAME = "NW-A55-Stock-Statistics-Summary-r20"
DATA_FILES = ("StatsPage.qml", "StatsButton.qml", "StatsGlyph.qml", "StatsTile.qml",
              "StatsWheel.qml", "Stats.js", "StatsWorker.js", "qmldir", "Extras.qml",
              "ClockSettings.qml", "ClockOverlay.qml", "TimerGlyph.qml", "TimerTile.qml",
              "TimerPage.qml", "CassetteScreen.qml", "WampyTape.qml")


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def tarball(destination, files):
    with destination.open("wb") as file, gzip.GzipFile(fileobj=file, mode="wb", mtime=0) as compressed:
        with tarfile.open(fileobj=compressed, mode="w") as archive:
            for name, data in files.items():
                member = tarfile.TarInfo(name)
                member.mode = 0o755 if name.endswith(".sh") or name in {"coverindex", "scrobbler"} else 0o644
                member.size = len(data)
                archive.addfile(member, io.BytesIO(data))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("audit", type=Path, help="Local copy of the stock 1.02 audit")
    parser.add_argument("coverindex", type=Path, help="Linux ARMv7 cover index executable")
    parser.add_argument("makensis", type=Path)
    parser.add_argument("output", type=Path, help="Empty local staging directory")
    parser.add_argument("--scrobbler", type=Path, required=True, help="Updated Linux ARM Scrobbler binary")
    parser.add_argument("--wrapped", action="store_true", help="Include the annual recap and playlist export")
    args = parser.parse_args()
    out = args.output.resolve()
    out.mkdir(parents=True, exist_ok=True)
    if any(out.iterdir()):
        raise ValueError(f"Staging directory must be empty: {out}")

    reference = args.audit / "native-package"
    stock = (args.audit / "system/vendor/sony/bin/HgrmMediaPlayerApp").read_bytes()
    runtime_path = RUNTIME.replace("-v20", "-w20") if args.wrapped else RUNTIME
    runtime, chunks = build(stock, runtime_path)
    name_prefix = NAME.replace("Summary", "Wrapped") if args.wrapped else NAME
    cover = args.coverindex.read_bytes()
    if cover[:6] != b"\x7fELF\x01\x01" or struct.unpack_from("<H", cover, 18)[0] != 40:
        raise ValueError("Cover index executable is not 32-bit ARM ELF")
    scrobbler = args.scrobbler.read_bytes()
    if scrobbler[:6] != b"\x7fELF\x01\x01" or struct.unpack_from("<H", scrobbler, 18)[0] != 40:
        raise ValueError("Scrobbler executable is not 32-bit ARM ELF")
    bootstrap = reference / "stock-stats.UPG"
    if sha256(bootstrap.read_bytes()) != BOOTSTRAP_HASH:
        raise ValueError("Existing updater bootstrap failed its checksum")
    files = {name: (SOURCE / name).read_text(encoding="utf-8").replace("walkman-stats-v20", Path(runtime_path).name).encode()
             for name in DATA_FILES}
    if args.wrapped:
        page = files["StatsPage.qml"].decode()
        files["StatsPage.qml"] = substitute(page, "wrappedEnabled: false", "wrappedEnabled: true").encode()
        files["StatsWrapped.qml"] = (SOURCE / "StatsWrapped.qml").read_bytes()
    data_names = " ".join(files)

    def edition(text):
        return (text.replace("walkman-stats-v20", Path(runtime_path).name)
                .replace("@DATA_FILES@", data_names)
                .replace("@COVER_OPTIONS@", "--wrapped" if args.wrapped else "")
                .replace("@EDITION@", "Wrapped" if args.wrapped else "Summary"))

    files["coverindex"] = cover
    verify = " &&\n    ".join(
        'sha_matches "$1/' + name + '" ' + sha256(data)
        for name, data in {"HgrmMediaPlayerApp": runtime, **files}.items()
    )
    for template in ("run.sh", "init.walkman-stats.sh"):
        text = (SOURCE / template).read_text(encoding="utf-8").replace("@VERIFY_PAYLOAD@", verify)
        text = text.replace("@SCROBBLER_HASH@", sha256(scrobbler))
        for name, (offset, _, _) in chunks.items():
            text = text.replace("@" + name.upper() + "_OFFSET@", str(offset))
        text = text.replace("@PATCH_BLOCKS@", "\n    ".join(
            '"$BB" dd if=' + name + '.block of="$stage/HgrmMediaPlayerApp" bs=1 seek=' + str(offset) +
            ' conv=notrunc || fail "could not patch ' + name + ' resource"'
            for name, (offset, _, _) in chunks.items()
        ))
        if any(placeholder in text for placeholder in ("@VERIFY_PAYLOAD@", "@CONTENTS_OFFSET@", "@LIBRARY_OFFSET@")):
            raise ValueError(f"Unresolved template placeholder: {template}")
        files[template] = edition(text).encode("utf-8")
    files["scrobbler"] = scrobbler
    for name, (_, chunk, _) in chunks.items():
        files[name + ".block"] = chunk
    files["product_info"] = (name_prefix + "\n").encode()
    tarball(out / "userdata.tar.gz", files)
    tarball(out / "userdata.uninstaller.tar.gz", {
        "run.sh": edition((SOURCE / "uninstall.sh").read_text(encoding="utf-8")).encode("utf-8"),
        "product_info": (name_prefix + " removal\n").encode(),
    })

    windows = out / "windows"
    (windows / "nw-a50").mkdir(parents=True)
    subprocess.run(["node", str(SOURCE / "build_updater.cjs"), str(reference.resolve()), str(out)], check=True)
    for name in ("script.nsh", "LICENSE.txt", "dvdfunc.nsh", "explorer.bmp", "device.bmp", "scsitool-nwz-v27.exe"):
        shutil.copyfile(reference / "windows" / name, windows / name)
    exe = name_prefix + ".exe"
    subprocess.run([str(args.makensis), "/V2", "/DAPPNAME=" + name_prefix, "/DOUTFILE=" + exe, "script.nsh"],
                   cwd=windows, check=True)
    deliverables = {
        exe: (windows / exe).read_bytes(),
        "WALKMAN-STATS-OFF": b"NW-A55-1.02\n",
        "README.txt": (SOURCE / "README.txt").read_bytes(),
        "import_wampy_skin.py": (SOURCE / "import_wampy_skin.py").read_bytes(),
    }
    deliverables["SHA256SUMS.txt"] = "".join(
        sha256(data) + "  " + name + "\n" for name, data in deliverables.items()
    ).encode("ascii")
    with zipfile.ZipFile(out / (name_prefix + ".zip"), "w", zipfile.ZIP_DEFLATED) as archive:
        for name, data in deliverables.items():
            archive.writestr(name, data)
        if archive.testzip() is not None:
            raise ValueError("Output archive did not round-trip")
    print("Runtime SHA-256:", sha256(runtime))
    print("Installer SHA-256:", sha256(deliverables[exe]))


if __name__ == "__main__":
    main()
