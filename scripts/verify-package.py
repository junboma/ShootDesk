"""Check FPK contents without extracting or changing a signed archive.

fnpack remains the signer. This verifies file hashes and package layout, not
the fnOS trust chain, developer account ownership, or server revocation status.
"""
import argparse
import hashlib
import io
import json
from pathlib import Path, PurePosixPath
import tarfile
import struct
import warnings


def members(archive):
    entries = {}
    for item in archive.getmembers():
        name = item.name.removeprefix('./')
        path = PurePosixPath(name)
        if path.is_absolute() or '..' in path.parts or name in entries:
            raise ValueError('Unsafe or duplicate archive path: ' + name)
        if item.issym() or item.islnk():
            raise ValueError('Unexpected archive link: ' + name)
        if item.type not in (tarfile.REGTYPE, tarfile.AREGTYPE, tarfile.DIRTYPE):
            raise ValueError('Unexpected archive member type: ' + name)
        entries[name] = item
    return entries


def private_material(name, app=False):
    path = PurePosixPath(name)
    filename = path.name.lower()
    if '.local' in path.parts or '.git' in path.parts:
        return True
    if filename.endswith(('.key', '.csr', '.log', '.env')) or '.env.' in filename:
        return True
    # SQLite sidecars carry the same private contents as their database.
    database = filename
    for suffix in ('-journal', '-wal', '-shm'):
        if database.endswith(suffix):
            database = database.removesuffix(suffix)
            break
    if database.endswith(('.db', '.db3', '.sqlite', '.sqlite2', '.sqlite3', '.s3db', '.sl3')):
        return True
    return app and filename.endswith('.exe')


def verify(file, signed=False, cert=None, strict_posix=False):
    permission_notes = []
    def archive_mode(item, label, executable=False):
        reasons = []
        if item.mode & 0o022:
            reasons.append('group/other writable')
        if item.isdir() and item.mode & 0o111 != 0o111:
            reasons.append('directory search bits missing')
        if executable and not item.mode & 0o111:
            reasons.append('execute bits missing')
        if reasons:
            note = label + ': archive mode ' + oct(item.mode) + ' (' + ', '.join(reasons) + '); fnOS extraction/execution behavior requires device verification'
            if strict_posix:
                raise AssertionError(note)
            permission_notes.append(note)
    with tarfile.open(file, 'r:*') as outer:
        entries = members(outer)
        files = {name: outer.extractfile(item).read() for name, item in entries.items() if item.isfile()}
    for name, item in entries.items():
        archive_mode(item, name, executable=item.isfile() and name.startswith('cmd/'))
        if private_material(name):
            raise ValueError('Private/development material in archive: ' + name)
    manifest = dict(line.split('=', 1) for line in files['manifest'].decode('utf-8').splitlines() if '=' in line)
    manifest = {key.strip(): value.strip() for key, value in manifest.items()}
    assert manifest['appname'] == 'lumotionflow'
    assert manifest['display_name'] == '拍摄档期'
    assert manifest['desktop_applaunchname'] == 'lumotionflow.main'
    assert manifest['disable_authorization_path'] == 'false'
    assert manifest['platform'] == 'x86'
    assert manifest['micro_app'] == 'true'
    assert manifest['ctl_stop'] == 'true'
    for icon, side in [('ICON.PNG',64),('ICON_256.PNG',256)]:
        assert files[icon][:8] == b'\x89PNG\r\n\x1a\n'
        assert struct.unpack('>II',files[icon][16:24]) == (side,side)
        assert len(files[icon]) <= 1024*1024
    resource = json.loads(files['config/resource'])
    assert resource['data-share']['shares'] == [{'name':'lumotionflow/photos'}]
    assert set(resource['api-scope']) == {'trim.file.sharedAccess','trim.file.userAcl','trim.file.path'}
    for name in ['install','upgrade','config']:
        steps = json.loads(files['wizard/'+name])
        assert isinstance(steps,list) and steps
        for step in steps:
            assert step['stepTitle'] and isinstance(step['items'],list)
            for item in step['items']:
                assert item['type'] in {'text','password','radio','checkbox','select','switch','tips'}
    assert manifest['checksum'] == hashlib.md5(files['app.tgz'], usedforsecurity=False).hexdigest()
    with tarfile.open(fileobj=io.BytesIO(files['app.tgz']), mode='r:gz') as app:
        inner = members(app)
        for name, item in inner.items():
            archive_mode(item, 'app.tgz/' + name, executable=name == 'bin/lumotionflow')
            if private_material(name, app=True):
                raise ValueError('Private/development material in app: ' + name)
        executable = app.extractfile(inner['bin/lumotionflow']).read(20)
        assert executable[:6] == b'\x7fELF\x02\x01'
        assert int.from_bytes(executable[18:20], 'little') == 62  # Linux amd64
        assert 'bin/feishu-probe' not in inner, 'Retired diagnostic helper must not ship'
        assert {name for name in inner if name.startswith('bin/') and inner[name].isfile()} == {'bin/lumotionflow'}, 'Unexpected executable in package'
        assert 'www/feishu-diagnostics.js' not in inner, 'Retired diagnostic UI must not ship'
        setup = app.extractfile(inner['setup.sh']).read()
        assert b'\r' not in setup, 'setup.sh 含 CRLF，必须使用 LF 换行'
        assert b'prepare_runtime_permissions()' in setup and b'chmod 0755 -- "$program"' in setup
        ui = json.loads(app.extractfile(inner['ui/config']).read())['.url']['lumotionflow.main']
        assert ui['gatewayPrefix'] == '/app/lumotionflow' and ui['title'] == '拍摄档期'
    for hook in ['main','install_init','install_callback','upgrade_init','upgrade_callback','uninstall_init','uninstall_callback','config_init','config_callback']:
        assert 'cmd/'+hook in entries, '缺少生命周期脚本 '+hook
    for name, item in entries.items():
        if item.isfile() and name.startswith('cmd/'):
            assert files[name].startswith(b'#!/bin/bash\n'), name + ' 必须使用 LF shebang'
            assert b'\r' not in files[name], name + ' 含 CRLF'
    for name in ['cmd/main', 'cmd/install_callback', 'cmd/upgrade_callback']:
        assert b'prepare_runtime_permissions ||' in files[name]
        assert b'\r' not in files[name]
    assert json.loads(files['config/privilege'])['defaults']['run-as'] == 'package'
    if signed:
        checks = json.loads(files['META-INF/checksums.json'])
        assert checks['version'] == 1 and checks['hash'] == 'sha256'
        listed = set()
        for row in checks['files']:
            assert row['path'] not in listed
            listed.add(row['path'])
            assert hashlib.sha256(files[row['path']]).hexdigest() == row['sha256'], row['path']
        assert listed == {name for name in files if not name.startswith('META-INF/')}
        signature = json.loads(files['META-INF/signature.json'])
        assert signature['version'] == 1 and signature['algorithm'] == 'RSA-SHA256' and signature['signature']
        if cert:
            assert files['META-INF/developer.crt'] == Path(cert).read_bytes()
    else:
        assert not any(name.startswith('META-INF/') for name in files)
    if permission_notes:
        warnings.warn('Archive permissions require fnOS deployment verification; this alone does not establish an fnOS installation failure.')
    return {'file': str(file), 'version': manifest['version'], 'signed_metadata': signed, 'permission_notes': permission_notes,
            'sha256': hashlib.sha256(Path(file).read_bytes()).hexdigest(), 'bytes': Path(file).stat().st_size}


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('file')
    parser.add_argument('--signed', action='store_true')
    parser.add_argument('--cert')
    parser.add_argument('--strict-posix', action='store_true', help='Reject group/other writes and missing executable/directory search bits; not a documented fnOS installer compatibility test')
    args = parser.parse_args()
    print(json.dumps(verify(args.file, args.signed, args.cert, args.strict_posix), ensure_ascii=True, indent=2))
