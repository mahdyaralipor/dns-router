#!/usr/bin/env bash
# Build the Debian package from the Linux binary; never touches system config.
set -euo pipefail
cd "$(dirname "$0")"

ver="${1:-}"
if [ -z "$ver" ]; then
  echo "usage: ./build-deb.sh <version>   e.g. ./build-deb.sh 1.0.20" >&2
  exit 2
fi
ver="${ver#v}"

./build.sh

stage="$(mktemp -d "${TMPDIR:-/tmp}/dnsrouter-deb.XXXXXX")"
trap 'rm -rf "$stage"' EXIT
pkg="$stage/dnsrouter"

install -Dm755 bin/dnsrouter "$pkg/usr/bin/dnsrouter"
install -Dm755 bin/dnsrouter-app "$pkg/usr/bin/dnsrouter-app"
install -Dm644 deploy/dnsrouter.desktop "$pkg/usr/share/applications/dnsrouter.desktop"
# Open the window at login too, so the app is always reachable after install.
install -Dm644 deploy/dnsrouter.desktop "$pkg/etc/xdg/autostart/dnsrouter.desktop"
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
Depends: ca-certificates, iproute2, libgtk-3-0
Homepage: https://github.com/mahdyaralipor/dns-router
Description: Per-app and per-domain split DNS router
 Routes only the DNS queries that match your app or domain rules to a
 custom resolver and keeps everything else on the system DNS. Includes a
 native desktop app and a systemd unit.
EOF

cat > "$pkg/DEBIAN/postinst" <<'EOF'
#!/bin/sh
set -e
if [ "$1" = "configure" ]; then
  if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload >/dev/null 2>&1 || true
    systemctl enable dnsrouter >/dev/null 2>&1 || true
    # restart also starts it on a fresh install and loads the new binary on upgrade
    if systemctl restart dnsrouter >/dev/null 2>&1 && systemctl is-active --quiet dnsrouter; then
      echo "dnsrouter is running — system DNS now goes through it."
    else
      echo "dnsrouter: service did not start; check: systemctl status dnsrouter"
    fi
  else
    echo "dnsrouter: systemd not running here; start it manually:"
    echo "  dnsrouter install && dnsrouter serve"
  fi
  if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database -q /usr/share/applications >/dev/null 2>&1 || true
  fi
  if command -v gtk-update-icon-cache >/dev/null 2>&1; then
    gtk-update-icon-cache -q -t /usr/share/icons/hicolor >/dev/null 2>&1 || true
  fi

  # Open the window in the desktop session that is already running. App Center
  # installs have no SUDO_USER, so find the graphical session instead.
  # Replace a window left open by the previous version with the new binary.
  if command -v pkill >/dev/null 2>&1; then
    pkill -x dnsrouter-app >/dev/null 2>&1 || true
  fi
  if command -v loginctl >/dev/null 2>&1 && command -v runuser >/dev/null 2>&1; then
    for u in $(loginctl list-sessions --no-legend 2>/dev/null | awk '{print $3}' | sort -u); do
      [ "$u" = "root" ] && continue
      uid=$(id -u "$u" 2>/dev/null) || continue
      [ -S "/run/user/$uid/bus" ] || continue
      # The session's own environment has the display and X authority.
      envs=$(runuser -u "$u" -- env XDG_RUNTIME_DIR="/run/user/$uid" \
        systemctl --user show-environment 2>/dev/null |
        grep -E '^(DISPLAY|WAYLAND_DISPLAY|XAUTHORITY)=' | tr '\n' ' ') || true
      [ -n "$envs" ] || continue
      home=$(getent passwd "$u" | cut -d: -f6) || home="/home/$u"
      runuser -u "$u" -- env HOME="$home" $envs \
        setsid /usr/bin/dnsrouter-app >/dev/null 2>&1 &
      break
    done
  fi

  cat <<'MSG'
dnsrouter installed and enabled. DNS Router is in the app menu (and opens
again at login). The service runs in the background.
Turn it off and restore the original DNS with:
  sudo systemctl disable --now dnsrouter
MSG
fi
EOF

cat > "$pkg/DEBIAN/prerm" <<'EOF'
#!/bin/sh
set -e
case "$1" in
  remove|deconfigure)
    # Stop first so ExecStopPost restores the original DNS before the binary goes.
    pkill -x dnsrouter-app >/dev/null 2>&1 || true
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
