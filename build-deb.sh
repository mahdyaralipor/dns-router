#!/usr/bin/env bash
# Build the Debian package from the Linux binary; never touches system config.
set -euo pipefail
cd "$(dirname "$0")"

ver="${1:-}"
if [ -z "$ver" ]; then
  echo "usage: ./build-deb.sh <version>   e.g. ./build-deb.sh 1.0.11" >&2
  exit 2
fi
ver="${ver#v}"

./build.sh

stage="$(mktemp -d "${TMPDIR:-/tmp}/dnsrouter-deb.XXXXXX")"
trap 'rm -rf "$stage"' EXIT
pkg="$stage/dnsrouter"

install -Dm755 bin/dnsrouter "$pkg/usr/bin/dnsrouter"
install -Dm755 deploy/dnsrouter-app "$pkg/usr/bin/dnsrouter-app"
install -Dm644 deploy/dnsrouter.desktop "$pkg/usr/share/applications/dnsrouter.desktop"
install -Dm644 README.md "$pkg/usr/share/doc/dnsrouter/README.md"
for size in 48 64 128 256 512; do
  install -Dm644 "deploy/icons/hicolor/${size}x${size}/apps/dnsrouter.png" \
    "$pkg/usr/share/icons/hicolor/${size}x${size}/apps/dnsrouter.png"
done
install -Dm644 deploy/icons/hicolor/scalable/apps/dnsrouter.svg \
  "$pkg/usr/share/icons/hicolor/scalable/apps/dnsrouter.svg"
mkdir -p "$pkg/lib/systemd/system"
# The packaged unit uses the system path, not the source-install /usr/local one.
sed 's#/usr/local/bin/dnsrouter#/usr/bin/dnsrouter#g' deploy/dnsrouter.service \
  > "$pkg/lib/systemd/system/dnsrouter.service"

mkdir -p "$pkg/DEBIAN"
cat > "$pkg/DEBIAN/control" <<EOF
Package: dnsrouter
Version: $ver
Architecture: amd64
Maintainer: mahdyaralipor <mahdyaralipor@users.noreply.github.com>
Section: net
Priority: optional
Installed-Size: $(du -sk "$pkg" | cut -f1)
Depends: ca-certificates
Recommends: xdg-utils
Homepage: https://github.com/mahdyaralipor/dns-router
Description: Per-app and per-domain split DNS router
 Routes only the DNS queries that match your app or domain rules to a
 custom resolver and keeps everything else on the system DNS. Includes a
 desktop app, local web UI and a systemd unit.
EOF

cat > "$pkg/DEBIAN/postinst" <<'EOF'
#!/bin/sh
set -e
if [ "$1" = "configure" ]; then
  systemctl daemon-reload >/dev/null 2>&1 || true
  if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database -q /usr/share/applications >/dev/null 2>&1 || true
  fi
  if command -v gtk-update-icon-cache >/dev/null 2>&1; then
    gtk-update-icon-cache -q -t /usr/share/icons/hicolor >/dev/null 2>&1 || true
  fi
  cat <<'MSG'
dnsrouter installed. Turn the split DNS on with:
  sudo systemctl enable --now dnsrouter
Turn it off and restore the original DNS with:
  sudo systemctl disable --now dnsrouter
Web UI: http://127.0.0.1:8377
MSG
fi
EOF

cat > "$pkg/DEBIAN/prerm" <<'EOF'
#!/bin/sh
set -e
case "$1" in
  remove|deconfigure)
    # Stop first so ExecStopPost restores the original DNS before the binary goes.
    systemctl stop dnsrouter >/dev/null 2>&1 || true
    systemctl disable dnsrouter >/dev/null 2>&1 || true
    # Also covers a manual `dnsrouter install` with no service running.
    dnsrouter uninstall >/dev/null 2>&1 || true
    ;;
esac
EOF

cat > "$pkg/DEBIAN/postrm" <<'EOF'
#!/bin/sh
set -e
if [ "$1" = "remove" ] || [ "$1" = "purge" ]; then
  systemctl daemon-reload >/dev/null 2>&1 || true
  if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database -q /usr/share/applications >/dev/null 2>&1 || true
  fi
  if command -v gtk-update-icon-cache >/dev/null 2>&1; then
    gtk-update-icon-cache -q -t /usr/share/icons/hicolor >/dev/null 2>&1 || true
  fi
fi
EOF

chmod 0755 "$pkg/DEBIAN/postinst" "$pkg/DEBIAN/prerm" "$pkg/DEBIAN/postrm"
find "$pkg" -type d -exec chmod 0755 {} +
chmod 0644 "$pkg/lib/systemd/system/dnsrouter.service" "$pkg/usr/share/doc/dnsrouter/README.md"

out="bin/dnsrouter_${ver}_amd64.deb"
dpkg-deb --build --root-owner-group "$pkg" "$out" >/dev/null
echo "OK: $out"
