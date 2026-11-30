#!/bin/sh
# Builds a release of Hopper into dist/:
#   Hopper.exe          the program (what the updater downloads)
#   Hopper.exe.sha256   its checksum (the updater refuses a file that does not match)
#   HopperSetup.exe     the installer for new installs (contains Hopper.exe)
#   hopper-<version>-source.zip
# Publish all four as the assets of a GitHub release tagged v<version>.
set -e
cd "$(dirname "$0")/.."
V=$(sed -n 's/^const Version = "\(.*\)"/\1/p' ui/app.go)
FLAGS='-H=windowsgui -s -w'
mkdir -p dist cmd/setup/payload
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$FLAGS" -o dist/Hopper.exe ./cmd/leappad2
cp dist/Hopper.exe cmd/setup/payload/Hopper.exe
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$FLAGS" -o dist/HopperSetup.exe ./cmd/setup
(cd dist && sha256sum Hopper.exe > Hopper.exe.sha256)
rm -f "dist/hopper-$V-source.zip"
# Works whatever the source folder is called (leapemu here, Hopper on GitHub).
zip -qr "dist/hopper-$V-source.zip" . -x 'dist/*' 'cmd/setup/payload/*' '.git/*' '.github/*'
echo "Hopper $V built in dist/"
