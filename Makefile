.PHONY: build run core app windows test verify integration screenshots icons
export CGO_ENABLED=0
build:
	go build -o build/myclash ./cmd/myclash
core:
	./scripts/core.sh
run: core build
	./build/myclash
app:
	./scripts/package.sh
windows:
	./scripts/package-windows.sh
test:
	go test ./...
verify: test
	go vet ./...
	go mod verify
integration: core
	MYCLASH_TEST_CORE="$(CURDIR)/build/mihomo" go test -count=1 ./internal/client ./internal/network ./internal/desktop
screenshots:
	MYCLASH_SHOTS="$(CURDIR)/build/screens" go test -count=1 ./internal/desktop
icons:
	go run ./tools/icon
	iconutil -c icns build/AppIcon.iconset -o assets/AppIcon.icns
	cp build/AppIcon.iconset/icon_512x512@2x.png assets/AppIcon.png
