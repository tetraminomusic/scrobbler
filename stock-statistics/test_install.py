"""Dry-run the generated updater's scripts with mounts redirected to a temporary directory."""

import os
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile

from build_resources import RUNTIME, build

package, audit = map(Path, sys.argv[1:3])
reference = audit / "system/vendor/sony/bin/HgrmMediaPlayerApp"
stock = reference.read_bytes()
runtime = RUNTIME.replace("-v12", "-w12") if "--wrapped" in sys.argv else RUNTIME
expected, _ = build(stock, runtime)

with tempfile.TemporaryDirectory(prefix="walkman-summary-install-") as directory:
    root = Path(directory)
    tools = root / "tools"
    ramdisk = root / "ramdisk"
    storage = root / "contents"
    system = root / "system"
    vendor = system / "vendor/unknown321"
    app = system / "vendor/sony/bin/HgrmMediaPlayerApp"
    patched = vendor / Path(runtime).name
    disabled = storage / "WALKMAN-STATS-OFF"
    bind_log = root / "bind.log"
    for path in (tools, ramdisk, storage, vendor / "bin", app.parent):
        path.mkdir(parents=True)

    busybox = tools / "busybox"
    busybox.write_text("""#!/bin/sh
tool=$1
shift
case "$tool" in
    mount)
        if [ "$1" = "-o" ]; then
            [ ! -e "$DISABLED" ] && [ "$FAIL_BIND" != 1 ] || exit 1
            printf '%s\n' "$*" >> "$BINDS"
        fi
        ;;
    umount|sync|sleep) ;;
    *) exec "$tool" "$@" ;;
esac
""")
    (tools / "nvpflag").write_text('#!/bin/sh\nprintf "%s\\n" "$MODEL"\n')
    for tool in tools.iterdir():
        tool.chmod(0o755)
    app.write_bytes(stock)
    scrobbler = vendor / "bin/scrobbler"
    scrobbler.write_bytes(b"existing scrobbler")
    scrobbler.chmod(0o755)
    shutil.copyfile(audit / "system/build.prop", system / "build.prop")
    shutil.copyfile(audit / "boot-init/init.scrobbler.rc", ramdisk / "init.scrobbler.rc")
    original_init = (audit / "boot-init/init.rc").read_text()
    hook = "    exec /bin/sh /init.walkman-stats.sh\n"
    init = ramdisk / "init.rc"
    init.write_text(original_init.replace("    class_start hagoromo\n", hook + "    class_start hagoromo\n"))
    prior = vendor / "walkman-stats-v11"
    prior.mkdir()
    (prior / "StatsPage.qml").write_text("prior summary")
    boot = ramdisk / "init.walkman-stats.sh"
    boot.write_text("original helper")
    initial_upgrade_init = init.read_bytes()
    history = storage / ".scrobbler.log"
    history.write_bytes(b"existing scrobbler history")

    def unpack(name, destination):
        with tarfile.open(package / name) as archive:
            archive.extractall(destination, filter="data")

    payload = root / "payload"
    remove = root / "remove"
    unpack("userdata.tar.gz", payload)
    unpack("userdata.uninstaller.tar.gz", remove)
    environment = dict(os.environ, PATH=str(tools) + ":/usr/bin:/bin",
                       INITRD_UNPACKED=str(ramdisk), DISABLED=str(disabled), BINDS=str(bind_log))

    def run(script, success=True, model="0x25000004", bind_fail="0"):
        command = script.read_text()
        substitutions = {
            "/system": str(system),
            "/xbin/busybox": str(busybox),
            "/contents": str(storage),
            "/opt2/stock/conf_bk": str(root / "unsupported-conf"),
            "/tmp/" + Path(runtime).name: str(root / "covers"),
            "/db/MTPDB.dat": str(root / "unused.db"),
        }
        for before, after in substitutions.items():
            command = command.replace(before, after)
        result = subprocess.run(["/bin/sh", "-c", command], cwd=script.parent,
                                env=dict(environment, MODEL=model, FAIL_BIND=bind_fail),
                                capture_output=True, text=True)
        assert (result.returncode == 0) == success, result.stdout + result.stderr

    original_chunk = (payload / "library.block").read_bytes()
    updated_scrobbler = (payload / "scrobbler").read_bytes()
    (payload / "scrobbler").write_bytes(b"bad executable")
    run(payload / "run.sh", success=False)
    assert scrobbler.read_bytes() == b"existing scrobbler" and not patched.exists()
    (payload / "scrobbler").write_bytes(updated_scrobbler)
    (payload / "library.block").write_bytes(b"bad patch")
    run(payload / "run.sh", success=False)
    assert init.read_bytes() == initial_upgrade_init and not patched.exists()
    assert boot.read_text() == "original helper"
    assert scrobbler.read_bytes() == b"existing scrobbler"
    (payload / "library.block").write_bytes(original_chunk)
    run(payload / "run.sh", success=False, model="0x25000003")
    run(payload / "run.sh")
    assert init.read_bytes() == initial_upgrade_init
    assert boot.read_text() == (payload / boot.name).read_text()
    assert (patched / app.name).read_bytes() == expected
    assert app.read_bytes() == stock
    assert scrobbler.read_bytes() == updated_scrobbler
    assert (prior / "StatsPage.qml").read_text() == "prior summary"
    run(payload / "run.sh")
    if "--other" in sys.argv:
        other = Path(sys.argv[sys.argv.index("--other") + 1])
        other_payload = root / "other-edition"
        with tarfile.open(other / "userdata.tar.gz") as archive:
            archive.extractall(other_payload, filter="data")
        run(other_payload / "run.sh")
        assert boot.read_bytes() == (other_payload / boot.name).read_bytes()
        assert init.read_bytes() == initial_upgrade_init
        run(payload / "run.sh")
        assert boot.read_bytes() == (payload / boot.name).read_bytes()
        assert init.read_bytes() == initial_upgrade_init and app.read_bytes() == stock
        assert history.read_bytes() == b"existing scrobbler history"
    wrapped = "--wrapped" in sys.argv
    assert (patched / "StatsWrapped.qml").exists() == wrapped
    assert ("wrappedEnabled: true" in (patched / "StatsPage.qml").read_text()) == wrapped
    assert (" --wrapped " in boot.read_text()) == wrapped
    # Do not execute the ARM helper during a simulated boot.
    boot.write_text(boot.read_text().replace('GOMEMLIMIT=24MiB GOMAXPROCS=1 "$payload/coverindex"', 'true'))
    run(boot, bind_fail="1")
    assert not bind_log.exists()
    run(boot)
    binds = bind_log.read_bytes()
    assert "enabled automatically" in (storage / "walkman-stats-boot.log").read_text()
    run(boot)
    assert bind_log.read_bytes() == binds + binds
    binds = bind_log.read_bytes()
    disabled.touch()
    run(boot)
    assert bind_log.read_bytes() == binds
    assert "WALKMAN-STATS-OFF is present" in (storage / "walkman-stats-boot.log").read_text()
    disabled.unlink()
    (patched / "StatsWheel.qml").write_bytes(b"corrupt")
    run(boot)
    assert bind_log.read_bytes() == binds
    assert "did not pass verification" in (storage / "walkman-stats-boot.log").read_text()
    run(remove / "run.sh")
    assert not boot.exists() and not patched.exists()
    assert init.read_text() == original_init
    assert app.read_bytes() == stock
    assert history.read_bytes() == b"existing scrobbler history"
    assert scrobbler.read_bytes() == updated_scrobbler
    print("Updater: migration, atomic Scrobbler update, resource diffs, corrupt payload, automatic boot, opt-out and uninstall passed")
