#!/bin/bash
# Official fnpack signing happens only after POSIX permissions are prepared.
set -euo pipefail
umask 077

build_root="$(CDPATH='' cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
fnpack_bin="${FNPACK:-fnpack}"
case "$(uname -s)" in Linux) ;; *) printf '%s\n' 'This signing build requires Linux.' >&2; exit 1 ;; esac
for dependency in go python3 "$fnpack_bin"; do command -v "$dependency" >/dev/null || { printf 'Missing build tool: %s\n' "$dependency" >&2; exit 1; }; done

if [ "$#" -ne 2 ]; then
  printf '%s\n' 'Usage: bash scripts/build-linux.sh /private/developer.key /private/developer.crt' >&2
  exit 1
fi
build_key="$(realpath -- "$1")"
build_cert="$(realpath -- "$2")"
case "$build_key" in "$build_root/package/"*) printf '%s\n' 'The signing key must stay outside package/.' >&2; exit 1 ;; esac

build_stage="$(mktemp -d "${TMPDIR:-/tmp}/lumotionflow-build.XXXXXXXX")"
cleanup_build() {
  # Delete only the exact temporary directory created above.
  case "$build_stage" in */lumotionflow-build.????????) rm -rf -- "$build_stage" ;; esac
}
trap cleanup_build EXIT
cp -R -- "$build_root/package" "$build_stage/package"
(
  cd -- "$build_root/backend"
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -trimpath -ldflags '-s -w' -o "$build_stage/package/app/bin/lumotionflow" .
  go mod download all
  go run ./cmd/packtool --notices "$build_stage/package/app/THIRD_PARTY_NOTICES.txt"
)
# Normalize the staged source before fnpack signs it; never rewrite a signed FPK.
python3 - "$build_stage/package" <<'PY'
from pathlib import Path
import sys
root = Path(sys.argv[1])
# Remove only the retired generated executable from this isolated build stage.
root.joinpath("app/bin/shootdesk").unlink(missing_ok=True)
for file in root.rglob('*'):
    if file.is_symlink():
        raise SystemExit('Symlink not allowed in package: ' + str(file))
    file.chmod(0o755 if file.is_dir() else 0o644)
for file in [*root.joinpath('cmd').iterdir(), *root.joinpath('app').rglob('*.sh')]:
    if file.is_file():
        file.write_bytes(file.read_bytes().replace(b'\r\n', b'\n'))
for file in root.joinpath('cmd').iterdir():
    if file.is_file():
        file.chmod(0o755)
root.joinpath('app/bin/lumotionflow').chmod(0o755)
PY
mkdir -p -- "$build_root/dist"
(
  cd -- "$build_stage"
  "$fnpack_bin" build --directory "$build_stage/package" --key "$build_key" --cert "$build_cert"
)
python3 "$build_root/scripts/verify-package.py" "$build_stage/lumotionflow.fpk" --signed --cert "$build_cert"
build_version="$(sed -n 's/^version=//p' "$build_stage/package/manifest" | tr -d '\r')"
cp -- "$build_stage/lumotionflow.fpk" "$build_root/dist/lumotionflow-${build_version}-signed.fpk"
printf 'Verified signed package: %s\n' "$build_root/dist/lumotionflow-${build_version}-signed.fpk"
