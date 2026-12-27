"""Exercise both installation entry points without network, root or systemd."""
import fcntl
import hashlib
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]


def script(path, body):
    path.write_text("#!/bin/bash\nset -eu\n" + body)
    path.chmod(0o755)


class Installer(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.bin = self.root / "bin"
        self.bin.mkdir()
        self.app = self.root / "s-ui"
        self.unit = self.root / "s-ui.service"
        self.manager = self.bin / "s-ui"
        self.events = self.root / "events"
        self.events.touch()
        self.db = self.app / "db/s-ui.db"
        self.files = self.root / "release/s-ui"
        self.files.mkdir(parents=True)
        self.env = {
            "PATH": f"{self.bin}:/usr/bin:/bin",
            "ROOT": str(self.root),
            "APP": str(self.app),
            "TMPDIR": str(self.root),
            "FAIL": "",
        }
        (self.root / "os-release").write_text("ID=ubuntu\nVERSION_ID=22.04\n")
        for name in ("install.sh", "s-ui.sh"):
            source = (ROOT / name).read_text()
            source = source.replace("$EUID -ne 0", "0 -ne 0")
            source = source.replace("/usr/local/s-ui", str(self.app))
            source = source.replace("/usr/bin/s-ui", str(self.manager))
            source = source.replace("/etc/systemd/system", str(self.root))
            source = source.replace("/etc/os-release", str(self.root / "os-release"))
            (self.root / name).write_text(source)
        (self.files / "s-ui.service").write_text("new unit")
        script(self.files / "s-ui.sh", "echo manager\n")
        script(self.files / "sui", r'''
echo "sui $1" >> "$ROOT/events"
case "$1" in
    -v) echo "S-UI Panel   ${REPORT:-1.6.12}"; echo "Sing-Box   1.14.9" ;;
    migrate)
        [[ "$FAIL" != migration ]] || exit 1
        echo migrated > "${SUI_DB_FOLDER:-$APP/db}/s-ui.db" ;;
    healthcheck) [[ "$FAIL" != health ]] ;;
    admin)
        mkdir -p "$SUI_DB_FOLDER"
        echo initial > "$SUI_DB_FOLDER/s-ui.db"
        if [[ "$FAIL" == admin ]]; then echo 'reset admin credentials failed'; exit 0; fi
        echo 'reset admin credentials success' ;;
    setting)
        for field in port path 'sub port' 'sub path'; do echo "set $field success"; done ;;
    *) exit 2 ;;
esac
''')
        script(self.bin / "arch", 'echo "${ARCH:-armv6l}"')
        script(self.bin / "sleep", "exit 0")
        script(self.bin / "cp", '''
if [[ "$FAIL" == backup && "$*" == *s-ui.db* ]]; then exit 1; fi
exec /bin/cp "$@"
''')
        script(self.bin / "systemctl", '''
echo "systemctl $*" >> "$ROOT/events"
[[ "$FAIL" != "$1" ]]
''')
        script(self.bin / "curl", r'''
echo "curl $*" >> "$ROOT/events"
[[ "$FAIL" != download ]] || exit 22
case "$*" in
    *repos/bryet/s-ui/releases/latest*) echo '{"tag_name":"v1.6.12"}' ;;
    *bryet/s-ui/main/install.sh*) cp "$ROOT/install.sh" "${!#}" ;;
    *bryet/s-ui/releases/download/v1.6.12/SHA256SUMS*) cp "$ROOT/SHA256SUMS" "${!#}" ;;
    *bryet/s-ui/releases/download/v1.6.12/s-ui-linux-*.tar.gz*) cp "$ROOT/archive" "${!#}" ;;
    *) exit 23 ;;
esac
''')

    def previous(self):
        self.app.mkdir(exist_ok=True)
        self.db.parent.mkdir(parents=True, exist_ok=True)
        self.db.write_text("original")
        Path(f"{self.db}-wal").write_text("pending")
        (self.app / "sui").write_text("old")
        self.unit.write_text("custom unit")
        self.manager.write_text("old manager")

    def package(self, arch="armv6", corrupt=False):
        archive = self.root / "archive"
        with tarfile.open(archive, "w:gz") as package:
            package.add(self.files, arcname="s-ui")
        if corrupt:
            archive.write_bytes(b"incomplete archive")
        digest = hashlib.sha256(archive.read_bytes()).hexdigest()
        (self.root / "SHA256SUMS").write_text(f"{digest}  s-ui-linux-{arch}.tar.gz\n")

    def invoke(self, *args, ok=False, name="install.sh", stdin="", **env):
        result = subprocess.run(
            ["bash", str(self.root / name), *args], cwd=self.root, env={**self.env, **env},
            input=stdin, capture_output=True, text=True, timeout=10,
        )
        self.assertEqual(result.returncode == 0, ok, result.stdout + result.stderr)
        self.assertEqual("面板已启动并通过监听检查" in result.stdout, ok, result.stdout)
        self.assertFalse(list(self.app.glob(".install-*")))
        return self.events.read_text()

    def check_backup(self):
        backups = list((self.app / "backup").glob("upgrade-*"))
        self.assertEqual(len(backups), 1)
        path = backups[0]
        self.assertEqual(path.stat().st_mode & 0o777, 0o700)
        for file, content in {"sui": "old", "unit": "custom unit", "manager": "old manager",
                              "db/s-ui.db": "original", "db/s-ui.db-wal": "pending"}.items():
            self.assertEqual((path / file).read_text(), content)

    def test_new_install(self):
        self.package("armv5")
        events = self.invoke(ok=True, ARCH="armv5tel")
        self.assertIn("s-ui-linux-armv5.tar.gz", events)
        self.assertNotIn("systemctl stop", events)
        self.assertNotIn("sui migrate", events)
        self.assertIn("sui healthcheck", events)
        self.assertEqual(self.db.read_text().strip(), "initial")

    def test_new_install_custom_folder(self):
        self.package()
        folder = self.root / "custom db"
        self.invoke(ok=True, SUI_DB_FOLDER=str(folder))
        self.assertIn(f'Environment="SUI_DB_FOLDER={folder}"', self.unit.read_text())
        self.assertTrue((folder / "s-ui.db").is_file())
        self.assertFalse(self.db.exists())

    def test_failed_configuration_can_be_retried(self):
        self.package()
        self.assertNotIn("systemctl enable", self.invoke(FAIL="admin"))
        self.assertFalse(self.db.exists())
        self.assertFalse((self.app / "sui").exists())
        self.invoke(ok=True)

    def test_bad_checksum(self):
        self.previous()
        self.package()
        (self.root / "archive").write_bytes(b"partial")
        self.assertNotIn("systemctl", self.invoke())
        self.assertEqual((self.app / "sui").read_text(), "old")

    def test_bad_archive(self):
        self.previous()
        self.package(corrupt=True)
        self.assertNotIn("systemctl", self.invoke())
        self.assertEqual(self.db.read_text(), "original")

    def test_wrong_version(self):
        self.previous()
        self.package()
        self.assertNotIn("systemctl", self.invoke(REPORT="1.6.120"))

    def test_reject_concurrent_install(self):
        self.previous()
        self.package()
        fd = os.open(self.app, os.O_RDONLY)
        try:
            fcntl.flock(fd, fcntl.LOCK_EX)
            self.assertNotIn("systemctl stop", self.invoke())
        finally:
            os.close(fd)
        self.assertEqual(self.db.read_text(), "original")

    def test_missing_database_is_not_a_fresh_install(self):
        self.previous()
        self.package()
        events = self.invoke(SUI_DB_FOLDER=str(self.root / "absent"))
        self.assertNotIn("systemctl stop", events)
        self.assertNotIn("sui admin", events)
        self.assertEqual((self.app / "sui").read_text(), "old")

    def test_incomplete_release(self):
        self.previous()
        (self.files / "s-ui.service").write_text("")
        self.package()
        self.assertNotIn("systemctl stop", self.invoke())
        self.assertEqual((self.app / "sui").read_text(), "old")

    def test_stop_failed(self):
        self.previous()
        self.package()
        self.assertNotIn("sui migrate", self.invoke(FAIL="stop"))
        self.assertEqual((self.app / "sui").read_text(), "old")

    def test_backup_failed_restarts_old_version(self):
        self.previous()
        self.package()
        events = self.invoke(FAIL="backup")
        self.assertIn("systemctl start s-ui", events)
        self.assertFalse(list((self.app / "backup").glob("upgrade-*")))
        self.assertNotIn("sui migrate", events)
        self.assertEqual((self.app / "sui").read_text(), "old")

    def test_migration_failed(self):
        self.previous()
        self.package()
        events = self.invoke(FAIL="migration")
        self.assertIn("sui migrate", events)
        self.assertNotIn("systemctl enable", events)
        self.assertNotIn("systemctl start", events)
        self.check_backup()

    def test_service_failed(self):
        self.previous()
        self.package()
        self.assertNotIn("sui healthcheck", self.invoke(FAIL="enable"))
        self.check_backup()

    def test_health_failed_does_not_overwrite_migrated_data(self):
        self.previous()
        self.package()
        self.assertIn("sui healthcheck", self.invoke(FAIL="health"))
        self.assertEqual(self.db.read_text().strip(), "migrated")
        self.check_backup()

    def test_management_update(self):
        self.previous()
        self.package()
        events = self.invoke("update", name="s-ui.sh", stdin="y\n", ok=True)
        self.assertLess(events.index("sui -v"), events.index("systemctl stop"))
        self.assertLess(events.index("sui migrate"), events.index("systemctl enable"))
        self.assertEqual(self.unit.read_text(), "custom unit")
        self.check_backup()

    def test_management_download_failed(self):
        self.previous()
        events = self.invoke("update", name="s-ui.sh", stdin="y\n", FAIL="download")
        self.assertIn("main/install.sh", events)
        self.assertNotIn("systemctl stop", events)

    def test_panel_upgrade(self):
        self.db = self.root / "custom db/s-ui.db"
        self.previous()
        stage = self.app / ".update-1234"
        self.files.rename(stage)
        (stage / "install.sh").write_text((self.root / "install.sh").read_text())
        events = self.invoke("--apply-upgrade", "v1.6.12", name=stage / "install.sh",
                             SUI_DB_FOLDER=str(self.db.parent), ok=True)
        self.assertNotIn("curl", events)
        self.assertIn("systemctl start s-ui", events)
        self.assertFalse(stage.exists())
        self.assertEqual(self.db.read_text().strip(), "migrated")
        self.check_backup()


if __name__ == "__main__":
    unittest.main()
