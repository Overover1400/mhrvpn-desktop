#!/usr/bin/env bash
# Notarize the macOS build with Apple's notary service.
#
# Required env vars:
#   APPLE_ID            - your Apple ID email
#   APPLE_TEAM_ID       - 10-char team identifier from developer.apple.com
#   APPLE_APP_PASSWORD  - app-specific password (NOT your iCloud password)
#                          generate at appleid.apple.com → App-Specific Passwords
#   SIGN_IDENTITY       - "Developer ID Application: Your Name (TEAMID)"
#
# Requires Xcode command-line tools (codesign, xcrun, ditto).
set -euo pipefail

APP_PATH="${APP_PATH:-build/bin/MasterHttpRelayVPN.app}"
ZIP_PATH="build/bin/MasterHttpRelayVPN.zip"

if [ ! -d "$APP_PATH" ]; then
  echo "App not found: $APP_PATH"
  echo "Run scripts/build-all.sh on macOS first."
  exit 1
fi

: "${APPLE_ID:?APPLE_ID is required}"
: "${APPLE_TEAM_ID:?APPLE_TEAM_ID is required}"
: "${APPLE_APP_PASSWORD:?APPLE_APP_PASSWORD is required}"
: "${SIGN_IDENTITY:?SIGN_IDENTITY is required}"

echo "==> Code-signing $APP_PATH"
codesign --deep --force \
  --options runtime \
  --timestamp \
  --sign "$SIGN_IDENTITY" \
  "$APP_PATH"

echo "==> Verifying signature"
codesign --verify --deep --strict --verbose=2 "$APP_PATH"

echo "==> Creating ZIP for notarization upload"
ditto -c -k --keepParent "$APP_PATH" "$ZIP_PATH"

echo "==> Submitting to Apple notary service"
xcrun notarytool submit "$ZIP_PATH" \
  --apple-id "$APPLE_ID" \
  --team-id "$APPLE_TEAM_ID" \
  --password "$APPLE_APP_PASSWORD" \
  --wait

echo "==> Stapling notarization ticket"
xcrun stapler staple "$APP_PATH"

echo "==> Verifying staple"
xcrun stapler validate "$APP_PATH"

echo
echo "Done. Re-zip the .app for distribution:"
echo "  ditto -c -k --keepParent \"$APP_PATH\" \"build/bin/MasterHttpRelayVPN-signed.zip\""
