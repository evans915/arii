#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

if ! xcrun --sdk iphoneos --show-sdk-path >/dev/null 2>&1; then
  echo "Needs the full Xcode app (not just the command line tools): install it from the App Store," >&2
  echo "then run: sudo xcode-select -s /Applications/Xcode.app" >&2
  exit 1
fi

echo "==> Building Go core (gomobile bind)"
go install golang.org/x/mobile/cmd/gobind
export PATH="$(go env GOPATH)/bin:$PATH"
rm -rf ios-plugin/Arii.xcframework
go tool gomobile bind -target ios,iossimulator -iosversion 15 -trimpath -ldflags '-s -w' \
  -o ios-plugin/Arii.xcframework ./mobile

echo "==> Building web UI and syncing it into the iOS project"
(cd frontend && npm install && npm run build && npx cap sync ios)

echo "==> Done. In Xcode: pick your iPhone, set your Team under Signing & Capabilities, and press Run."
if [[ "${1:-}" != "--no-open" ]]; then
  open ios/App/App.xcodeproj
fi
