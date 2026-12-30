#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
version=v1.19.36
geover=0e965f09d1cf93ef249de5ac9e5ddc0668388409
mkdir -p build
tmp=$(mktemp -d build/download.XXXXXXXX)
trap 'rm -rf "$tmp"' EXIT
if [ "${1:-}" != "geo-only" ]; then
  case "$(uname -sm)" in
    "Darwin arm64") arch=arm64; sum=49ef7ee8877093f645c1c3b233af7846411591fca2c02c95e9626ae558536acb ;;
    "Darwin x86_64") arch=amd64; sum=d6a4947b68651be583b503eac1e7bd1f5e3e735e338c373738c6673a423cac95 ;;
    *) echo "Please install Mihomo for your platform and set MYCLASH_CORE" >&2; exit 1 ;;
  esac
  archive=build/mihomo-darwin-$arch-$version.gz
  if [ ! -f "$archive" ] || ! echo "$sum  $archive" | shasum -a 256 -c - >/dev/null 2>&1; then
    curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --max-time 150 "https://github.com/MetaCubeX/mihomo/releases/download/$version/mihomo-darwin-$arch-$version.gz" -o "$tmp/archive"
    echo "$sum  $tmp/archive" | shasum -a 256 -c -
    mv "$tmp/archive" "$archive"
  fi
  echo "$sum  $archive" | shasum -a 256 -c -
  gzip -dc "$archive" > "$tmp/mihomo"
  chmod 755 "$tmp/mihomo"
  mv "$tmp/mihomo" build/mihomo
  build/mihomo -v
fi

fetch_geo() {
  src="$1"
  dst="$2"
  gz="$3"
  digest="$4"
  if [ ! -f "build/$dst" ] || ! echo "$digest  build/$dst" | shasum -a 256 -c - >/dev/null 2>&1; then
    downloaded=0
    for url in \
      "https://testingcf.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@$geover/$src" \
      "https://fastly.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@$geover/$src" \
      "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/$geover/$src"
    do
      if curl --compressed --proto '=https' --proto-redir '=https' -fsSL --retry 2 --max-time 150 "$url" -o "$tmp/geo"; then
        if echo "$digest  $tmp/geo" | shasum -a 256 -c - >/dev/null 2>&1; then
          downloaded=1
          break
        fi
      fi
    done
    if [ "$downloaded" -ne 1 ]; then
      echo "Failed to download and verify $src" >&2
      exit 1
    fi
    mv "$tmp/geo" "build/$dst"
  fi
  echo "$digest  build/$dst" | shasum -a 256 -c -
  if [ ! -f "build/$gz" ] || [ "build/$dst" -nt "build/$gz" ]; then
    gzip -n -9 -c "build/$dst" > "$tmp/geo.gz"
    mv "$tmp/geo.gz" "build/$gz"
  fi
}

fetch_geo geoip.metadb geoip.metadb "geoip.metadb-$geover.gz" dcb23b25de6160f033c0cab357e9d611fca1fd635a174e5466e84463a0d536a1
fetch_geo geosite.dat GeoSite.dat "geosite.dat-$geover.gz" d2102ff074f10e8ebdd5d53e34af7c75a72cb1226ae041427e129c43f49eae67
fetch_geo GeoLite2-ASN.mmdb ASN.mmdb "asn.mmdb-$geover.gz" 397f7c0549849a70463779c0710aa17c098ab705d98d0231f97e4cf4127a88c8
