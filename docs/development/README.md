# Develop arii

To work on the relay, refer to the [relay instructions](../../relay/README.md#development).

- [Build from source](#build-from-source)
- [How Go and the UI connect](#how-go-and-the-ui-connect)
- [Desktop releases](#desktop-releases)
- [Android](#android)
- [iOS](#ios)
- [Publish a release](#publish-a-release)
- [Code signing](#code-signing)
- [Project files](#project-files)

Use the main project folder for these commands, unless the instructions name a different folder.

## Build from source

You need Go 1.26 or newer, Node.js 20 or newer, and the Wails v3 CLI. Use the same Wails version as `go.mod` and `frontend/package.json`.

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
wails3 doctor
```

`wails3 doctor` checks for missing tools.

| System | Other requirements |
|---|---|
| Windows | NSIS to build installers. Run `winget install NSIS.NSIS`. |
| macOS | Xcode command line tools |
| Linux | C build tools, `pkg-config`, `libgtk-4-dev`, and `libwebkitgtk-6.0-dev` on Ubuntu or Debian |

On Windows, this script installs missing tools, runs tests, and builds arii:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\setup-windows.ps1
```

If you have `make`, use these commands:

| Command | Result |
|---|---|
| `make deps` | Updates Go modules and installs the UI packages |
| `make dev` | Starts arii and reloads it when you change the code |
| `make bindings` | Updates the TypeScript bindings from Go |
| `make licenses` | Updates the license notices |
| `make test` | Runs the Go tests with the race detector, which requires cgo |
| `make build` | Builds arii for your computer in `build/bin/` |

To run the UI tests, use `npm test` in the `frontend` folder.

If you change a package that is part of arii, run `make licenses`. On Windows without `make`, run `node scripts/licenses.mjs`. Commit the changes to `frontend/public/licenses.txt`. CI checks that this file is current. If you add an Android or iOS library, also add its license to the script.

On Windows without `make`, use these commands to install the packages and start development mode:

```powershell
go mod tidy
cd frontend
npm install
cd ..
wails3 task dev
```

To build the Windows apps and installers, use these commands:

```powershell
wails3 package GOARCH=amd64
wails3 package GOARCH=arm64
```

arii normally opens only one window. To test with more than one window on Windows or Linux, start each copy with `--new-instance`.

## How Go and the UI connect

Go defines the methods, data types, and events that the UI uses. Run `make bindings` to create the matching TypeScript files in `frontend/bindings`. Do not edit those files. If you use Git, commit them with your Go changes. CI checks that they are current.

Desktop and phone apps use the same bindings. `frontend/src/native.ts` selects how the UI connects to Go. It also supports a browser preview for UI development. The preview does not run Go. It cannot join sessions or change rolls.

If you add a Go method for the UI, also add it to `bind` in `mobile/mobile.go`. A test checks for missing methods.

## Desktop releases

| System | Command | Output |
|---|---|---|
| macOS, Intel and Apple Silicon | `make darwin && make dmg` | `.app` and `.dmg` |
| Windows, x64 and ARM64 | `make windows` | `.exe` files and installers |
| Linux, x64 | `make linux-amd64 && make package-linux` | `.tar.gz` and `.deb` |
| Linux, ARM64 | `make linux-arm64 && make package-linux` | `.tar.gz` and `.deb` |

Build the macOS app on macOS. Build each Linux app on Linux with the same processor type.

## Android

The Android app uses [Capacitor](https://capacitorjs.com) for the UI and gomobile for the Go code. `AriiPlugin.java` connects them. You do not need to install gomobile. Its version is set in `go.mod`.

You need JDK 21, the Android SDK, and the Android NDK. On Windows, install the JDK with this command:

```powershell
winget install Microsoft.OpenJDK.21
```

Download the command line tools from the [Android Studio page](https://developer.android.com/studio). Use `sdkmanager` to install these packages:

```powershell
sdkmanager "platform-tools" "platforms;android-36" "build-tools;36.1.0" "ndk;28.2.13676358"
```

If you have not installed the UI packages, run `npm install` in the `frontend` folder. Build the app from the project folder:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\build-android.ps1
```

The script creates `build/bin/arii-debug.apk` for ARM phones. On macOS and Linux, use `make android`.

| Windows option | Result |
|---|---|
| `-Install` | Installs the app on a connected phone with USB debugging on |
| `-Emulator` | Adds support for x86_64 emulators |
| `-Release` | Builds a smaller APK without a signature |
| `-Version 1.2.3` | Sets the version before the build |

On macOS and Linux, use `make android EMULATOR=1` to add emulator support.

A debug APK uses a development key from the computer that built it. You can use this APK for tests. You must sign a release APK before you can install it. Use the same key for each update, and keep a safe backup of the key.

## iOS

The iOS app uses the same UI and Go code as the Android app. The code in `ios-plugin/` connects them. The Xcode project is in `ios/`.

You need a Mac with Xcode, Go, and Node.js. Run this command:

```bash
make ios
```

The command builds the Go code and the UI. It also opens Xcode.

1. In Xcode, select your iPhone or iPad.
2. Open **Signing & Capabilities**.
3. Select your team.
4. Click **Run**.

With a free Apple ID, the app works on your own devices for 7 days. After that, build and install it again. To share the app through TestFlight, you must join the Apple Developer Program.

iOS can ask for access to your local network when you use a local network session. Allow this access.

## Publish a release

Push a tag that starts with `v`, such as `v0.1.0`. GitHub Actions builds the Windows, macOS, and Linux files. It publishes them with SHA-256 checksums.

## Code signing

Code signing is optional. Without the settings below, the Windows files do not have a signature. The macOS app has a basic signature that does not identify the developer.

For macOS, add these GitHub secrets:

- `APPLE_CERTIFICATE_BASE64`
- `APPLE_CERTIFICATE_PASSWORD`
- `APPLE_SIGNING_IDENTITY`
- `APPLE_ID`
- `APPLE_TEAM_ID`
- `APPLE_APP_PASSWORD`

For Windows with SignPath, add the GitHub secret `SIGNPATH_API_TOKEN`. Add these GitHub variables:

- `SIGNPATH_ORGANIZATION_ID`
- `SIGNPATH_PROJECT_SLUG`
- `SIGNPATH_SIGNING_POLICY_SLUG`
- `SIGNPATH_ARTIFACT_CONFIGURATION_SLUG`

## Project files

| Path | Contents |
|---|---|
| `main.go` | Desktop app setup |
| `internal/roller/` | Dice rolls and random values |
| `internal/session/` | Sessions, encryption, DM features, and combat |
| `mobile/` | Go code for the phone apps |
| `frontend/` | React and TypeScript UI for all apps |
| `frontend/bindings/` | Generated TypeScript files |
| `frontend/public/licenses.txt` | Generated license notices |
| `relay/` | Cloudflare relay |
| `docs/` | Player and developer guides |
| `android/` | Android app |
| `ios/` | iOS app |
| `ios-plugin/` | Connection between Go and the iOS UI |
| `build/` | Icons, app settings, and the Windows installer |
| `scripts/` | Build and setup scripts |
| `Taskfile.yml` | Desktop build tasks |
| `.github/workflows/` | Tests and release builds |
