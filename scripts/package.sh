#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
./scripts/core.sh
arch=$(go env GOARCH)
geover=0e965f09d1cf93ef249de5ac9e5ddc0668388409
cp "build/mihomo-darwin-$arch-v1.19.36.gz" internal/client/mihomo.gz
cp "build/geoip.metadb-$geover.gz" internal/client/geoip.metadb.gz
cp "build/geosite.dat-$geover.gz" internal/client/geosite.dat.gz
cp "build/asn.mmdb-$geover.gz" internal/client/asn.mmdb.gz
trap 'rm -f internal/client/mihomo.gz internal/client/geoip.metadb.gz internal/client/geosite.dat.gz internal/client/asn.mmdb.gz' EXIT
digest=$(shasum -a 256 build/mihomo | awk '{print $1}')
flags="-s -w -X myclash/internal/client.coreHash=$digest -X github.com/egoist/mygo.production=1"
export CGO_ENABLED=0
MYCLASH_TEST_CORE="$PWD/build/mihomo" go test -tags bundled -ldflags "$flags" -count=1 ./internal/client ./internal/desktop ./internal/network
go build -tags bundled,mygo_noinspector -ldflags "$flags" -trimpath -o build/myclash-standalone ./cmd/myclash
app=build/myclash.app
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources/licenses"
cp assets/Info.plist "$app/Contents/"
cp assets/AppIcon.icns "$app/Contents/Resources/"
cp -f licenses/* "$app/Contents/Resources/licenses/"
cp build/myclash-standalone "$app/Contents/MacOS/myclash"
plutil -lint "$app/Contents/Info.plist"
codesign --force --sign - "$app"
codesign --verify --strict --verbose "$app"
ditto -c -k --keepParent "$app" "build/myclash-0.1.0-darwin-$arch.zip"
ls -lh "build/myclash-0.1.0-darwin-$arch.zip" build/myclash-standalone
shasum -a 256 "build/myclash-0.1.0-darwin-$arch.zip" build/myclash-standalone >build/SHA256SUMS
