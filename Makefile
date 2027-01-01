# Local builds only. Needs Go 1.24+ and the Xcode command line tools.
VERSION  := 0.1.0
APP      := build/Kuwait Cocktail.app
MIN      := 14.5
IDENTITY ?= -
export MACOSX_DEPLOYMENT_TARGET := $(MIN)
export CGO_CFLAGS := -O2 -mmacosx-version-min=$(MIN)
export CGO_LDFLAGS := -O2 -mmacosx-version-min=$(MIN)
GO_LD := -s -w

.PHONY: app universal run test e2e dmg clean

app: ## App for this Mac
	@$(MAKE) bundle ARCHS=$(shell go env GOARCH)

universal: ## App for Apple silicon and Intel
	@$(MAKE) bundle ARCHS="arm64 amd64"

.PHONY: bundle
bundle:
	@rm -rf "$(APP)"; mkdir -p "$(APP)/Contents/MacOS" "$(APP)/Contents/Resources" build/bin
	@for a in $(ARCHS); do CGO_ENABLED=1 GOARCH=$$a go build -trimpath -ldflags "$(GO_LD)" -o build/bin/$$a ./cmd/kuwaitcocktail || exit 1; done
	@lipo -create $(addprefix build/bin/,$(ARCHS)) -output "$(APP)/Contents/MacOS/kuwaitcocktail"
	@cp assets/Kuwait-Cocktail.icns "$(APP)/Contents/Resources/"
	@sed -e 's/@VERSION@/$(VERSION)/g' -e 's/@MIN@/$(MIN)/g' packaging/Info.plist > "$(APP)/Contents/Info.plist"
	@codesign --force --options runtime --entitlements packaging/entitlements.plist --sign "$(IDENTITY)" "$(APP)"
	@codesign --verify --strict "$(APP)" && echo "Built $(APP)"

run: app
	open "$(APP)"

test:
	go vet ./...
	go test ./...

e2e: ## Real WebKit, scripted AI, nothing leaves the machine
	go build -o build/bin/e2e ./cmd/e2e && ./build/bin/e2e

dmg: universal
	@rm -rf build/dmg "build/Kuwait-Cocktail-$(VERSION).dmg"; mkdir -p build/dmg
	@cp -R "$(APP)" build/dmg/ && ln -s /Applications build/dmg/Applications
	@hdiutil create -quiet -volname "Kuwait Cocktail" -srcfolder build/dmg -format UDZO "build/Kuwait-Cocktail-$(VERSION).dmg"
	@rm -rf build/dmg; echo "Built build/Kuwait-Cocktail-$(VERSION).dmg"

clean:
	rm -rf build
