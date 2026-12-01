APP      := arii
VERSION  ?= 0.1.0
WAILS    := wails3
BIN      := build/bin
DIST     := dist
comma    := ,

.PHONY: help deps doctor dev bindings licenses test build version darwin dmg windows linux-amd64 linux-arm64 package-linux android ios clean

help:
	@echo "make deps           install Go + npm dependencies"
	@echo "make dev            live-reload dev mode"
	@echo "make bindings       regenerate frontend/bindings after changing Go services"
	@echo "make licenses       update the license notices after changing a package"
	@echo "make test           run the roller + session unit tests (race detector needs cgo)"
	@echo "make build          build for the current OS/arch"
	@echo "make darwin         macOS universal .app (run on macOS)"
	@echo "make dmg            macOS .dmg from the universal .app"
	@echo "make windows        Windows amd64 + arm64 exes and NSIS installers"
	@echo "make linux-amd64    Linux x64 binary (run on Linux x64)"
	@echo "make linux-arm64    Linux arm64 binary (run on Linux arm64)"
	@echo "make package-linux  .tar.gz + .deb for the binary just built"
	@echo "make android        Android debug APK (needs JDK 21, Android SDK + NDK; Windows: scripts/build-android.ps1)"
	@echo "make ios            iOS: Go framework + web UI, then opens Xcode (macOS with Xcode)"

deps:
	go mod tidy
	cd frontend && npm install

doctor:
	$(WAILS) doctor

dev:
	$(WAILS) task dev

bindings:
	$(WAILS) task bindings

licenses:
	node scripts/licenses.mjs

test:
	go vet ./internal/... ./mobile/...
	go test -race -count=1 ./internal/... ./mobile/...

version:
	node scripts/set-version.mjs $(VERSION)

build: version
	$(WAILS) build VERSION=$(VERSION)

darwin: version
	$(WAILS) package GOOS=darwin VERSION=$(VERSION)

dmg:
	mkdir -p $(DIST) build/dmg
	rm -rf build/dmg/*
	cp -R $(BIN)/$(APP).app build/dmg/
	ln -s /Applications build/dmg/Applications
	hdiutil create -volname "$(APP)" -srcfolder build/dmg -ov -format ULMO $(DIST)/$(APP)-$(VERSION)-macos-universal.dmg

windows: version
	$(WAILS) package GOOS=windows GOARCH=amd64 VERSION=$(VERSION)
	$(WAILS) package GOOS=windows GOARCH=arm64 VERSION=$(VERSION)

linux-amd64: version
	$(WAILS) build GOOS=linux GOARCH=amd64 VERSION=$(VERSION)

linux-arm64: version
	$(WAILS) build GOOS=linux GOARCH=arm64 VERSION=$(VERSION)

package-linux:
	bash scripts/package-linux.sh "$(VERSION)" "$$(go env GOARCH)"

# The rm is there because reusing an old APK can leave MBs of empty space in it.
android: version
	mkdir -p android/app/libs $(BIN)
	go install golang.org/x/mobile/cmd/gobind
	PATH="$$(go env GOPATH)/bin:$$PATH" go tool gomobile bind -target android/arm64,android/arm$(if $(EMULATOR),$(comma)android/amd64) \
		-androidapi 24 -javapkg app.arii.core -trimpath -ldflags '-s -w' -o android/app/libs/arii.aar ./mobile
	cd frontend && npm run build && npx cap sync android
	rm -rf android/app/build/outputs/apk android/app/build/intermediates/incremental/packageDebug
	cd android && ./gradlew assembleDebug --console=plain -q
	cp android/app/build/outputs/apk/debug/app-debug.apk $(BIN)/$(APP)-debug.apk

ios: version
	bash scripts/build-ios.sh

clean:
	rm -rf $(BIN) $(DIST) build/dmg frontend/dist
