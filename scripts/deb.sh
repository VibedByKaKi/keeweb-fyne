#!/bin/bash
# Build a .deb from the binary: deb.sh BINARY ICON VERSION OUT
set -euo pipefail
bin=$1 icon=$2 version=$3 out=$4
root=$(mktemp -d)
install -Dm755 "$bin" "$root/usr/bin/keeweb"
install -Dm644 "$icon" "$root/usr/share/icons/hicolor/512x512/apps/keeweb.png"
install -Dm644 /dev/stdin "$root/usr/share/applications/keeweb.desktop" <<D
[Desktop Entry]
Type=Application
Name=KeeWeb
Comment=Password manager for KeePass databases
Exec=keeweb
Icon=keeweb
Categories=Utility;Security;
Terminal=false
D
size=$(du -sk "$root/usr" | cut -f1)
install -d "$root/DEBIAN"
cat > "$root/DEBIAN/control" <<C
Package: keeweb
Version: $version
Architecture: amd64
Maintainer: VibedByKaKi <noreply@github.com>
Installed-Size: $size
Depends: libc6, libgl1, libx11-6, libxcursor1, libxrandr2, libxinerama1, libxi6, libxxf86vm1, libxkbcommon0, libwayland-client0, libwayland-egl1, libwayland-cursor0
Section: utils
Priority: optional
Homepage: https://github.com/VibedByKaKi/keeweb-fyne
Description: KeeWeb clone built with Fyne
 Opens and saves KeePass (kdbx) databases.
C
dpkg-deb --build --root-owner-group "$root" "$out"
