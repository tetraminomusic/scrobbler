"""Verify the checksum gate recovered from the generated UPG."""

import hashlib
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

package = Path(sys.argv[1]).resolve()
script = (package / "bootstrap-check.sh").read_text()
entry = re.search(r"^install\(\) \{\n.*?^\}", script, re.M | re.S).group()
archives = [(package / name).read_bytes() for name in ("userdata.tar.gz", "userdata.uninstaller.tar.gz")]
assert all(hashlib.sha256(data).hexdigest() in entry for data in archives)
entry = entry.replace("/xbin/busybox sha256sum", "/usr/bin/sha256sum")
entry = entry.replace('/bin/sh "$USERDATA_DIR/run.sh"', '/bin/sh "$MOCK"')
code = """log() { printf '%s\n' "$1" >> "$LOG_FILE"; }
""" + entry + "\ninstall\nprintf 'repack reached\\n'\n"

with tempfile.TemporaryDirectory(prefix="walkman-upgrader-gate-") as directory:
    root = Path(directory)
    mock = root / "mock.sh"
    marker = root / "trace"
    mock.write_text('test -f run.sh && printf "%s\\n" reached >> "$TEST_TRACE"; exit "$RUN_STATUS"\n')
    common = dict(os.environ, RM="/bin/rm", MKDIR="/bin/mkdir", TAR="/bin/tar", WORKDIR=str(root),
                  MOCK=str(mock), TEST_TRACE=str(marker), LOG_FILE=str(root / "log"),
                  INITRD_UNPACKED=str(root / "ramdisk"))

    for label, payload, expected, child in (
        ("install", archives[0], 0, True),
        ("uninstall", archives[1], 0, True),
        ("corrupt", archives[0] + b"bad", 1, False),
        ("child-failed", archives[0], 1, True),
    ):
        archive = root / (label + ".tar.gz")
        archive.write_bytes(payload)
        marker.unlink(missing_ok=True)
        environment = dict(common, USERDATA=str(archive), USERDATA_DIR=str(root / (label + "-extracted")),
                           RUN_STATUS="9" if label == "child-failed" else "0")
        run = subprocess.run(["/bin/sh", "-c", code], env=environment, capture_output=True, text=True)
        assert run.returncode == expected and marker.exists() == child, (label, run)
        assert ("repack reached" in run.stdout) == (expected == 0), (label, run)

print("Packaged UPG accepts both release archives, rejects modified data and blocks failed installs before repacking.")
