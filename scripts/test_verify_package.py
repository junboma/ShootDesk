"""Small synthetic FPK regressions; no dist package, signing key or NAS needed."""
import hashlib
import importlib.util
import io
import json
from pathlib import Path
import struct
import tarfile
import tempfile
import unittest
import warnings


spec = importlib.util.spec_from_file_location('verify_package', Path(__file__).with_name('verify-package.py'))
verifier = importlib.util.module_from_spec(spec)
spec.loader.exec_module(verifier)

HOOKS = ('main', 'install_init', 'install_callback', 'upgrade_init', 'upgrade_callback',
         'uninstall_init', 'uninstall_callback', 'config_init', 'config_callback')


def entry(data=b'', mode=0o644, kind=tarfile.REGTYPE):
    return data, mode, kind


def archive(entries):
    output = io.BytesIO()
    with tarfile.open(fileobj=output, mode='w:gz') as target:
        for name, (data, mode, kind) in entries.items():
            item = tarfile.TarInfo(name)
            item.mode, item.type = mode, kind
            item.size = len(data) if kind == tarfile.REGTYPE else 0
            if kind in (tarfile.SYMTYPE, tarfile.LNKTYPE):
                item.linkname = 'manifest'
            target.addfile(item, io.BytesIO(data) if item.size else None)
    return output.getvalue()


def fixture(outer_changes=None, inner_changes=None):
    elf = bytearray(20)
    elf[:6] = b'\x7fELF\x02\x01'
    elf[18:20] = (62).to_bytes(2, 'little')
    inner = {
        'bin': entry(mode=0o755, kind=tarfile.DIRTYPE),
        'bin/lumotionflow': entry(bytes(elf), 0o755),
        'www': entry(mode=0o755, kind=tarfile.DIRTYPE),
        'www/index.html': entry(b'<html>fixture</html>'),
        'setup.sh': entry(b'prepare_runtime_permissions() { chmod 0755 -- "$program"; }\n'),
        'ui': entry(mode=0o755, kind=tarfile.DIRTYPE),
        'ui/config': entry(json.dumps({'.url': {'lumotionflow.main': {
            'gatewayPrefix': '/app/lumotionflow', 'title': '拍摄档期'}}}).encode()),
    }
    inner.update(inner_changes or {})
    app = archive(inner)
    manifest = '\n'.join((
        'appname=lumotionflow', 'display_name=拍摄档期', 'version=0.0.0',
        'desktop_applaunchname=lumotionflow.main', 'disable_authorization_path=false',
        'platform=x86', 'micro_app=true', 'ctl_stop=true',
        'checksum=' + hashlib.md5(app, usedforsecurity=False).hexdigest(),
    )).encode()
    outer = {
        'manifest': entry(manifest),
        'app.tgz': entry(app),
        'cmd': entry(mode=0o755, kind=tarfile.DIRTYPE),
        'config': entry(mode=0o755, kind=tarfile.DIRTYPE),
        'config/resource': entry(json.dumps({'data-share': {'shares': [{'name': 'lumotionflow/photos'}]},
            'api-scope': ['trim.file.sharedAccess', 'trim.file.userAcl', 'trim.file.path']}).encode()),
        'config/privilege': entry(b'{"defaults":{"run-as":"package"}}'),
        'wizard': entry(mode=0o755, kind=tarfile.DIRTYPE),
    }
    for side, name in ((64, 'ICON.PNG'), (256, 'ICON_256.PNG')):
        outer[name] = entry(b'\x89PNG\r\n\x1a\n' + bytes(8) + struct.pack('>II', side, side))
    for name in ('install', 'upgrade', 'config'):
        outer['wizard/' + name] = entry(b'[{"stepTitle":"Fixture","items":[{"type":"tips"}]}]')
    for name in HOOKS:
        outer['cmd/' + name] = entry(b'#!/bin/bash\nprepare_runtime_permissions || exit 1\n', 0o755)
    outer.update(outer_changes or {})
    return archive(outer)


class PackageVerificationTests(unittest.TestCase):
    def verify(self, outer=None, inner=None, strict=False):
        with tempfile.TemporaryDirectory(prefix='lumotionflow-package-test-') as folder:
            file = Path(folder) / 'fixture.fpk'
            file.write_bytes(fixture(outer, inner))
            with warnings.catch_warnings(record=True) as notices:
                warnings.simplefilter('always')
                result = verifier.verify(file, strict_posix=strict)
            return result, notices

    def test_normalized_unsigned_package_passes_strict(self):
        result, notices = self.verify(strict=True)
        self.assertEqual(result['permission_notes'], [])
        self.assertEqual(notices, [])
        self.assertFalse(result['signed_metadata'])
        self.assertEqual(result['version'], '0.0.0')

    def test_permissions_report_both_layers_and_strict_rejects(self):
        for layer, name, item, reason in (
            ('outer', 'cmd', entry(mode=0o777, kind=tarfile.DIRTYPE), 'group/other writable'),
            ('inner', 'www', entry(mode=0o777, kind=tarfile.DIRTYPE), 'group/other writable'),
            ('outer', 'release.txt', entry(b'public', 0o666), 'group/other writable'),
            ('inner', 'www/index.html', entry(b'public', 0o666), 'group/other writable'),
            ('outer', 'config', entry(mode=0o644, kind=tarfile.DIRTYPE), 'directory search bits missing'),
            ('inner', 'www', entry(mode=0o754, kind=tarfile.DIRTYPE), 'directory search bits missing'),
            ('outer', 'cmd/main', entry(b'#!/bin/bash\nprepare_runtime_permissions || exit 1\n'), 'execute bits missing'),
            ('inner', 'bin/lumotionflow', entry(b'\x7fELF\x02\x01' + bytes(12) + b'\x3e\x00'), 'execute bits missing'),
        ):
            with self.subTest(layer=layer, name=name, mode=oct(item[1])):
                changes = {layer: {name: item}}
                result, notices = self.verify(**changes)
                label = ('app.tgz/' if layer == 'inner' else '') + name + ':'
                self.assertEqual(len(result['permission_notes']), 1)
                self.assertTrue(result['permission_notes'][0].startswith(label))
                self.assertIn(reason, result['permission_notes'][0])
                self.assertEqual(len(notices), 1)
                with self.assertRaisesRegex(AssertionError, reason):
                    self.verify(**changes, strict=True)

    def test_every_unsafe_permission_is_reported(self):
        result, _ = self.verify(
            outer={'cmd': entry(mode=0o777, kind=tarfile.DIRTYPE), 'release.txt': entry(b'public', 0o666)},
            inner={'www': entry(mode=0o777, kind=tarfile.DIRTYPE), 'www/index.html': entry(b'public', 0o666)})
        self.assertEqual(len(result['permission_notes']), 4)

    def test_special_members_and_links_rejected_in_both_layers(self):
        for layer in ('outer', 'inner'):
            for kind in (tarfile.FIFOTYPE, tarfile.CHRTYPE, tarfile.BLKTYPE, tarfile.CONTTYPE,
                         tarfile.SYMTYPE, tarfile.LNKTYPE):
                with self.subTest(layer=layer, kind=kind):
                    with self.assertRaisesRegex(ValueError, 'Unexpected archive (member type|link)'):
                        self.verify(**{layer: {'unexpected': entry(kind=kind)}})

    def test_private_files_rejected_in_both_layers(self):
        for layer in ('outer', 'inner'):
            for name in ('.env', '.env.production', 'config/.env.local', 'config/service.env.local',
                         'studio.db', 'studio.db-journal', 'studio.db-wal', 'studio.db-shm',
                         'studio.sqlite', 'studio.sqlite3-wal', 'studio.sqlite2', 'studio.db3',
                         'studio.s3db', 'studio.sl3', 'STUDIO.SQLITE3-SHM', 'developer.key',
                         'developer.csr', 'app.log', '.local/cache.txt', 'nested/.git/config'):
                with self.subTest(layer=layer, name=name):
                    with self.assertRaisesRegex(ValueError, 'Private/development material'):
                        self.verify(**{layer: {name: entry(b'private fixture')}})

    def test_certificate_is_not_private_key_material(self):
        self.assertFalse(verifier.private_material('META-INF/developer.crt'))
        result, _ = self.verify(inner={'META-INF/developer.crt': entry(b'public certificate fixture')}, strict=True)
        self.assertEqual(result['permission_notes'], [])


if __name__ == '__main__':
    unittest.main(verbosity=2)
