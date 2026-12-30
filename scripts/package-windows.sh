#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export CGO_ENABLED=0 GOWORK=off
out="$PWD/build/windows"
mkdir -p "$out/tools"
work=$(mktemp -d "$out/stage.XXXXXXXX")
trap 'rm -rf "$work"' EXIT
version=v1.19.36

# Also support unpacked Homebrew bottles for a local build without system installs.
for tool in "$out"/tools/makensis/*/bin/makensis; do
  if ! command -v makensis >/dev/null && [ -x "$tool" ]; then
    export PATH="$(dirname "$tool"):$PATH" NSISDIR="$(dirname "$tool")/../share/nsis"
  fi
done
for tool in "$out"/tools/sevenzip/*/libexec/7zz; do
  if [ -x "$tool" ]; then export PATH="$(dirname "$tool"):$PATH"; fi
done
command -v makensis >/dev/null || { echo "Install NSIS (makensis) first" >&2; exit 1; }
seven=$(command -v 7zz || command -v 7z) || { echo "Install 7-Zip first" >&2; exit 1; }
mygo_version=$(go list -m -f '{{.Version}}' github.com/egoist/mygo)
GOBIN="$out/tools" go install "github.com/egoist/mygo/cmd/mygo@$mygo_version"

# Generate platform resources and embed assets in an isolated source tree.
./scripts/core.sh geo-only
cp -R cmd internal assets licenses go.mod go.sum mygo.json "$work/"
mkdir "$work/locales"
echo '{}' > "$work/locales/zh-Hans.json"
app_version=$(cd "$work" && python3 - <<'PY'
import json
from pathlib import Path
p = Path('mygo.json')
config = json.loads(p.read_text())
config['resources'] = ['licenses']
config['i18n'] = {'source': 'zh-Hans'}
p.write_text(json.dumps(config))
print(config['version'])
PY
)
gzip -n -9 -c build/geoip.metadb > "$work/internal/client/geoip.metadb.gz"
gzip -n -9 -c build/GeoSite.dat > "$work/internal/client/geosite.dat.gz"
gzip -n -9 -c build/ASN.mmdb > "$work/internal/client/asn.mmdb.gz"

for arch in amd64 arm64; do
  case "$arch" in
    amd64) target=amd64-v1; sum=a8d1ed596cf647bcc6075a4b277c75b5a11335e4c8d894efc3d663c412f99da1 ;;
    arm64) target=arm64; sum=814bfafc43d5d5ddc51b7cf9d8c97f8a083a84b8ba9aab1a002d6ca4a69a96ed ;;
  esac
  name="mihomo-windows-$target-$version.zip"
  archive="$out/$name"
  if ! echo "$sum  $archive" | shasum -a 256 -c - >/dev/null 2>&1; then
    curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --max-time 180 \
      "https://github.com/MetaCubeX/mihomo/releases/download/$version/$name" -o "$work/archive.zip"
    echo "$sum  $work/archive.zip" | shasum -a 256 -c -
    mv "$work/archive.zip" "$archive"
  fi
  echo "$sum  $archive" | shasum -a 256 -c -
  unzip -p "$archive" "mihomo-windows-$target.exe" > "$work/mihomo.exe"
  digest=$(shasum -a 256 "$work/mihomo.exe" | awk '{print $1}')
  gzip -n -9 -c "$work/mihomo.exe" > "$work/internal/client/mihomo.gz"
  (
    cd "$work"
    flags="-X myclash/internal/client.coreHash=$digest"
    go test -tags bundled -ldflags "$flags" -count=1 -run '^TestBundledCoreExtraction$' ./internal/client
    GOFLAGS=-tags=bundled MYGO_LDFLAGS="$flags" \
      "$out/tools/mygo" build -platform "windows/$arch" -o build
  )

  dir="$work/build/windows-$arch"
  setup="myclash-setup-$app_version-$arch.exe"
  check="$work/check-$arch"
  "$seven" x -y "-o$check" "$dir/$setup" myclash.exe 'licenses/*' >/dev/null
  cmp "$dir/myclash.exe" "$check/myclash.exe"
  diff -r licenses "$check/licenses"
  python3 - "$arch" "$check/myclash.exe" "$work" "$digest" <<'PY'
import struct, sys
from pathlib import Path
arch, exe, root, digest = sys.argv[1:]
root = Path(root)
app = Path(exe).read_bytes()
for binary in (app, (root/'mihomo.exe').read_bytes()):
    pe = struct.unpack_from('<I', binary, 60)[0]
    if struct.unpack_from('<4sH', binary, pe) != (b'PE\0\0', {'amd64':0x8664, 'arm64':0xaa64}[arch]):
        sys.exit('Windows executable architecture mismatch')
    if binary is app and struct.unpack_from('<H', binary, pe+24+68)[0] != 2:
        sys.exit('Missing Windows GUI subsystem')
for asset in ['mihomo.gz', 'geoip.metadb.gz', 'geosite.dat.gz', 'asn.mmdb.gz']:
    if (root/'internal/client'/asset).read_bytes() not in app:
        sys.exit('Not bundled: ' + asset)
if digest.encode() not in app:
    sys.exit('Missing Mihomo checksum')
print('Verified', arch, 'installer, GUI, licenses, core and Geo data')
PY
  mv "$dir/$setup" "$work/$setup"
done
(cd "$work" && shasum -a 256 myclash-setup-*.exe > SHA256SUMS)
mv "$work"/myclash-setup-*.exe "$work/SHA256SUMS" "$out/"
(cd "$out" && shasum -a 256 -c SHA256SUMS)
