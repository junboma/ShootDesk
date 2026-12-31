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
        entries[name] = item
    return entries


def verify(file, signed=False, cert=None, strict_posix=False):
    permission_notes = []
    def executable_mode(item, label):
        if not item.mode & 0o111 or item.mode & 0o022:
            note = label + ': archive mode ' + oct(item.mode) + '; fnOS extraction/execution behavior requires device verification'
            if strict_posix:
                raise AssertionError(note)
            permission_notes.append(note)
    with tarfile.open(file, 'r:*') as outer:
        entries = members(outer)
        files = {name: outer.extractfile(item).read() for name, item in entries.items() if item.isfile()}
    for name in files:
        if name.endswith(('.key', '.csr', '.db', '.log', '.env')) or '.local' in PurePosixPath(name).parts:
            raise ValueError('Private/development material in archive: ' + name)
    manifest = dict(line.split('=', 1) for line in files['manifest'].decode('utf-8').splitlines() if '=' in line)
    manifest = {key.strip(): value.strip() for key, value in manifest.items()}
    assert manifest['appname'] == 'shootdesk'
    assert manifest['display_name'] == '摄影档期'
    assert manifest['desktop_applaunchname'] == 'shootdesk.main'
    assert manifest['disable_authorization_path'] == 'false'
    assert manifest['platform'] == 'x86'
    assert manifest['micro_app'] == 'true'
    assert manifest['ctl_stop'] == 'true'
    for icon, side in [('ICON.PNG',64),('ICON_256.PNG',256)]:
        assert files[icon][:8] == b'\x89PNG\r\n\x1a\n'
        assert struct.unpack('>II',files[icon][16:24]) == (side,side)
        assert len(files[icon]) <= 1024*1024
    resource = json.loads(files['config/resource'])
    assert resource['data-share']['shares'] == [{'name':'shootdesk/photos'}]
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
        for name in inner:
            if name.endswith(('.key', '.csr', '.db', '.log', '.exe', '.env')) or name.startswith(('.local/', '.git/')):
                raise ValueError('Private/development material in app: ' + name)
        executable = app.extractfile(inner['bin/shootdesk']).read(20)
        executable_mode(inner['bin/shootdesk'], 'bin/shootdesk')
        assert executable[:6] == b'\x7fELF\x02\x01'
        assert int.from_bytes(executable[18:20], 'little') == 62  # Linux amd64
        assert 'bin/feishu-probe' not in inner, 'Retired diagnostic helper must not ship'
        assert 'www/feishu-diagnostics.js' not in inner, 'Retired diagnostic UI must not ship'
        setup = app.extractfile(inner['setup.sh']).read()
        assert b'\r' not in setup, 'setup.sh 含 CRLF，必须使用 LF 换行'
        if strict_posix:
            assert not inner['setup.sh'].mode & 0o022, 'setup.sh 不应允许其他用户写入'
        assert b'prepare_runtime_permissions()' in setup and b'chmod 0755 -- "$program"' in setup
        ui = json.loads(app.extractfile(inner['ui/config']).read())['.url']['shootdesk.main']
        assert ui['gatewayPrefix'] == '/app/shootdesk' and ui['title'] == '摄影档期'
    for hook in ['main','install_init','install_callback','upgrade_init','upgrade_callback','uninstall_init','uninstall_callback','config_init','config_callback']:
        assert 'cmd/'+hook in entries, '缺少生命周期脚本 '+hook
    for name, item in entries.items():
        if item.isfile() and name.startswith('cmd/'):
            executable_mode(item, name)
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
        warnings.warn('Official Windows fnpack archive uses non-POSIX modes; this alone does not establish an fnOS installation failure.')
    return {'file': str(file), 'version': manifest['version'], 'signed_metadata': signed, 'permission_notes': permission_notes,
            'sha256': hashlib.sha256(Path(file).read_bytes()).hexdigest(), 'bytes': Path(file).stat().st_size}


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('file')
    parser.add_argument('--signed', action='store_true')
    parser.add_argument('--cert')
    parser.add_argument('--strict-posix', action='store_true', help='Require executable POSIX modes; not a documented fnOS installer compatibility test')
    args = parser.parse_args()
    print(json.dumps(verify(args.file, args.signed, args.cert, args.strict_posix), ensure_ascii=True, indent=2))
