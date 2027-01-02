# Local builds only. Needs Go 1.26+ and the Xcode command line tools.
VERSION  := 0.22.0
APP      := build/Kuwait Cocktail.app
MIN      := 14.5
IDENTITY ?= -
export MACOSX_DEPLOYMENT_TARGET := $(MIN)
export CGO_CFLAGS := -O2 -mmacosx-version-min=$(MIN)
export CGO_LDFLAGS := -O2 -mmacosx-version-min=$(MIN)
GO_LD := -s -w -X github.com/jamalxcode/kuwaitcocktail/internal/browser.Version=$(VERSION)

VAULT := internal/platform/vault/libkcvault.a

.PHONY: app universal run test e2e dmg release clean blocklist

app: ## App for this Mac
	@$(MAKE) bundle ARCHS=$(shell go env GOARCH)

universal: ## App for Apple silicon and Intel
	@$(MAKE) bundle ARCHS="arm64 amd64"

# CryptoKit is Swift-only, so the key vault is a small static library.
$(VAULT): internal/platform/vault/vault.swift Makefile
	@mkdir -p build/vault
	@for a in arm64 x86_64; do xcrun swiftc -O -parse-as-library -emit-library -static -module-name KCVault -target $$a-apple-macos$(MIN) $< -o build/vault/$$a.a || exit 1; done
	@lipo -create build/vault/arm64.a build/vault/x86_64.a -output $@

.PHONY: bundle
bundle: $(VAULT)
	@rm -rf "$(APP)"; mkdir -p "$(APP)/Contents/MacOS" "$(APP)/Contents/Resources" build/bin; rm -f $(addprefix build/bin/,$(ARCHS))
	@for a in $(ARCHS); do CGO_ENABLED=1 GOARCH=$$a go build -trimpath -ldflags "$(GO_LD)" -o build/bin/$$a ./cmd/kuwaitcocktail || exit 1; done
	@lipo -create $(addprefix build/bin/,$(ARCHS)) -output "$(APP)/Contents/MacOS/kuwaitcocktail"
	@cp assets/Kuwait-Cocktail.icns "$(APP)/Contents/Resources/"
	@sed -e 's/@VERSION@/$(VERSION)/g' -e 's/@MIN@/$(MIN)/g' packaging/Info.plist > "$(APP)/Contents/Info.plist"
	@codesign --force --options runtime --entitlements packaging/entitlements.plist --sign "$(IDENTITY)" "$(APP)"
	@codesign --verify --strict "$(APP)" && echo "Built $(APP)"

run: app
	open "$(APP)"

test: $(VAULT)
	go vet ./...
	go test -count=1 ./...

e2e: $(VAULT) ## Real WebKit, scripted AI, nothing leaves the machine
	go build -o build/bin/e2e ./cmd/e2e && ./build/bin/e2e && KC_PART=new ./build/bin/e2e && KC_PART=media ./build/bin/e2e && KC_PART=queue ./build/bin/e2e

dmg: universal
	@rm -rf build/dmg "build/Kuwait-Cocktail-$(VERSION).dmg"; mkdir -p build/dmg
	@cp -R "$(APP)" build/dmg/ && ln -s /Applications build/dmg/Applications
	@hdiutil create -quiet -volname "Kuwait Cocktail" -srcfolder build/dmg -format UDZO "build/Kuwait-Cocktail-$(VERSION).dmg"
	@rm -rf build/dmg; echo "Built build/Kuwait-Cocktail-$(VERSION).dmg"

release: dmg ## Disk image plus the signature that lets the browser install it
	@go run ./cmd/sign "build/Kuwait-Cocktail-$(VERSION).dmg" $(VERSION)

blocklist: ## Refresh the tracker list (downloads EasyList and EasyPrivacy)
	go run ./cmd/blocklist

clean:
	rm -rf build $(VAULT)
