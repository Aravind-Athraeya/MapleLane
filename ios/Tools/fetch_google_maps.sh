#!/bin/bash
#
# Fetches the Google Maps SDK for iOS into ios/Vendor/.
#
# 8.3.1 on purpose. It is the last release that builds with Xcode 14, which
# is the last Xcode that runs on macOS 12 — and this project is developed on
# a 2015 MacBook Pro, which Apple caps at macOS 12. Later releases need
# Xcode 15 (8.4.0), Xcode 16 (10.0.0) or Xcode 26 (10.8.0).
#
# This pins only the *map drawing*. Routes come from the Routes API on the
# server, which is a web service with its own versioning and is unaffected
# by how old this framework is.
#
# 85 MB extracted, so it is gitignored rather than committed. Run this once
# after cloning, then re-run Tools/generate_project.py.
set -euo pipefail

VERSION="8.3.1"
URL="https://dl.google.com/dl/cpdc/0534b50e455af493/GoogleMaps-${VERSION}.tar.gz"
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEST="$HERE/Vendor/GoogleMaps-${VERSION}"

if [ -d "$DEST/Maps/Frameworks/GoogleMaps.xcframework" ]; then
  echo "Google Maps $VERSION already in $DEST"
  exit 0
fi

echo "Fetching Google Maps SDK $VERSION…"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
curl -fL --progress-bar "$URL" -o "$TMP/gmaps.tar.gz"

mkdir -p "$DEST"
tar xzf "$TMP/gmaps.tar.gz" -C "$DEST"
# The demos are two thirds of the download and nothing links them.
rm -rf "$DEST/Example" "$DEST/SwiftExample" "$DEST/M4B"

# Xcode 14 rejects a 'HeadersPath' key on a framework entry inside an
# XCFramework Info.plist — "'HeadersPath' is not supported for a 'framework'".
# Two of these three carry one, and it is redundant: the headers already live
# inside each .framework bundle. Stripping it is the standard workaround and
# changes nothing about what is linked.
python3 - "$DEST" <<'PY'
import plistlib, sys, pathlib

root = pathlib.Path(sys.argv[1])
for info in root.glob("*/Frameworks/*.xcframework/Info.plist"):
    with info.open("rb") as handle:
        data = plistlib.load(handle)
    changed = False
    for entry in data.get("AvailableLibraries", []):
        if entry.pop("HeadersPath", None) is not None:
            changed = True
    if changed:
        with info.open("wb") as handle:
            plistlib.dump(data, handle)
        print(f"  stripped HeadersPath from {info.parent.name}")
PY

echo "Installed to $DEST"
echo "Now run: python3 Tools/generate_project.py"
