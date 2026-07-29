#!/usr/bin/env bash
# PiTV installer — turns a stock Raspberry Pi OS (64-bit) into the kiosk
# appliance. Idempotent: safe to re-run. Run with sudo ON THE PI.
#
#   sudo bash scripts/install.sh
#
# Proven on real hardware: Raspberry Pi OS *with desktop*, Debian Trixie, arm64,
# on a Pi 4. Works on Lite too (the display-manager disable below is a no-op
# there). Wi-Fi is expected to be already configured (set it in Raspberry Pi
# Imager's gear menu when flashing). SoftAP onboarding is a later slice, not here.
set -euo pipefail

if [ "$(id -u)" -ne 0 ]; then echo "run with sudo"; exit 1; fi
REPO="$(cd "$(dirname "$0")/.." && pwd)"
PITV_USER=pitv
GO_VER=1.22.6

log(){ printf '\n\033[1;36m== %s\033[0m\n' "$*"; }

# ---- sanity -------------------------------------------------------------
ARCH="$(dpkg --print-architecture || true)"
[ "$ARCH" = "arm64" ] || echo "WARN: expected arm64, got '$ARCH' — continuing anyway"

# ---- packages -----------------------------------------------------------
log "Installing packages (labwc, chromium, network, mdns, tools)"
export DEBIAN_FRONTEND=noninteractive
apt-get update -y
apt-get install -y --no-install-recommends \
  labwc chromium chromium-l10n \
  network-manager avahi-daemon avahi-utils \
  plymouth plymouth-themes \
  fonts-dejavu-core ca-certificates curl unclutter qrencode
# Widevine (proprietary; RPi Foundation package). Absent on some mirrors — the
# appliance still runs without it (YouTube/Jellyfin work; commercial DRM won't).
apt-get install -y libwidevinecdm0 2>/dev/null || echo "NOTE: libwidevinecdm0 not available — DRM services will not play until installed"

# ---- pitv user ----------------------------------------------------------
log "Creating locked-down '$PITV_USER' user"
if ! id -u "$PITV_USER" >/dev/null 2>&1; then
  useradd -m -s /bin/bash "$PITV_USER"
fi
# Groups needed for GPU (video/render), input (input), audio, and tty login.
for g in video render input audio tty netdev; do usermod -aG "$g" "$PITV_USER" 2>/dev/null || true; done
HOME_PITV="$(getent passwd "$PITV_USER" | cut -d: -f6)"

# ---- Go toolchain (build the daemon on-device) --------------------------
ensure_go(){
  if command -v go >/dev/null 2>&1; then
    local v; v="$(go version | grep -oE 'go[0-9]+\.[0-9]+' | tr -d go)"
    local maj="${v%%.*}" min="${v##*.}"
    if [ "$maj" -gt 1 ] || { [ "$maj" -eq 1 ] && [ "$min" -ge 21 ]; }; then GO=go; return; fi
  fi
  if [ ! -x /usr/local/go/bin/go ]; then
    log "Installing Go $GO_VER (arm64)"
    curl -fsSL "https://go.dev/dl/go${GO_VER}.linux-arm64.tar.gz" -o /tmp/go.tgz
    rm -rf /usr/local/go && tar -C /usr/local -xzf /tmp/go.tgz && rm -f /tmp/go.tgz
  fi
  GO=/usr/local/go/bin/go
}
ensure_go

log "Building pitv-daemon"
( cd "$REPO" && GOFLAGS=-buildvcs=false "$GO" build -o /usr/local/bin/pitv-daemon ./daemon )
install -m 0755 "$REPO/scripts/pair.sh" /usr/local/bin/pitv-pair
install -m 0755 "$REPO/scripts/pitv-cdp-nav" /usr/local/bin/pitv-cdp-nav
mkdir -p /usr/share/pitv
cp -r "$REPO/web" /usr/share/pitv/web
# "/" must serve a page, not a directory listing. Ship index.html as a copy of
# the phone controller so a bare https://<pi>:8443/ lands somewhere real; the
# pair flow points explicitly at /phone.html.
cp "$REPO/web/phone.html" /usr/share/pitv/web/index.html

# ---- state dir ----------------------------------------------------------
install -d -o "$PITV_USER" -g "$PITV_USER" -m 0700 /var/lib/pitv

# ---- console-only boot (no desktop) ------------------------------------
# On "with desktop" images a display-manager (lightdm) grabs the GPU/DRM master
# and the kiosk gets a black screen. Boot to the multi-user (console) target and
# disable lightdm so labwc on tty1 owns the display. No-op on Lite images.
log "Booting to console (disabling desktop display-manager)"
systemctl set-default multi-user.target >/dev/null 2>&1 || true
systemctl disable lightdm >/dev/null 2>&1 || true

# ---- autologin pitv on tty1 --------------------------------------------
log "Enabling autologin for '$PITV_USER' on tty1"
mkdir -p /etc/systemd/system/getty@tty1.service.d
cat >/etc/systemd/system/getty@tty1.service.d/autologin.conf <<EOF
[Service]
ExecStart=
ExecStart=-/sbin/agetty --autologin $PITV_USER --noclear %I \$TERM
EOF

# ---- start labwc on tty1 login -----------------------------------------
BP="$HOME_PITV/.bash_profile"
if ! grep -q 'exec labwc' "$BP" 2>/dev/null; then
  cat >>"$BP" <<'EOF'

# PiTV: launch the kiosk compositor on the console.
# labwc runs the startup script via -s (its autostart file is NOT picked up
# reliably on this build), so the daemon+Chromium chain lives in pitv-start.sh.
if [ "$(tty)" = "/dev/tty1" ] && [ -z "${WAYLAND_DISPLAY:-}" ]; then
  exec labwc -s "$HOME/.config/labwc/pitv-start.sh"
fi
EOF
fi

# ---- labwc startup script: run the daemon (which owns Chromium) ---------
# Launched via `labwc -s` from .bash_profile (see above). The daemon serves a
# loopback HTTP listener on :8090 (what Chromium loads — no cert prompt) AND a
# TLS listener on :8443 (what phones connect to for WebCrypto). So the launcher
# URL is plain http://127.0.0.1:8090 and Chromium does NOT need
# --ignore-certificate-errors.
# KEYRING NOTE (the big one, 2026-07-28): the pitv user autologins via getty
# with NO password, so the GNOME login keyring is never unlocked. Chromium then
# tries to open it on startup, a modal "Unlock Keyring" dialog blocks it, and the
# page never paints → white screen + endless watchdog "hang" recovery. The daemon
# passes --password-store=basic (in daemon/supervisor.go chromeArgs) so Chromium
# never touches the keyring. Do NOT remove that flag.
# GPU NOTE: do NOT add --use-gl=egl — it conflicts with rpi-chromium-mods'
# --use-angle=gles (→ gl=none) and crash-loops the GPU process. Leaving the ANGLE
# default intact gives working GPU compositing AND hardware video decode: with the
# H.264 filter (h264ify.js, auto-applied to the youtube app), YouTube plays on the
# Pi's V4L2 hardware decoder at 0 dropped frames / ~24% CPU. Verified 2026-07-28.
log "Writing labwc startup script (daemon + managed Chromium)"
install -d -o "$PITV_USER" -g "$PITV_USER" "$HOME_PITV/.config/labwc"
cat >"$HOME_PITV/.config/labwc/pitv-start.sh" <<'EOF'
#!/bin/sh
# Hide the pointer when idle.
unclutter --timeout 3 --jitter 10 &
# Cheap supervisor for the daemon itself; the daemon supervises Chromium.
while :; do
  /usr/local/bin/pitv-daemon \
    -web /usr/share/pitv/web -tls \
    -launch-chrome -chrome /usr/bin/chromium \
    -launcher http://127.0.0.1:8090/grid.html \
    -state /var/lib/pitv/devices.json \
    -config /var/lib/pitv/config.json \
    -cert /var/lib/pitv/cert.pem -key /var/lib/pitv/key.pem \
    -profile /var/lib/pitv/chrome \
    -chrome-extra "--ozone-platform=wayland --enable-features=VaapiVideoDecoder --start-fullscreen --autoplay-policy=no-user-gesture-required" \
    >>/var/lib/pitv/daemon.log 2>&1
  sleep 2
done &
EOF
chmod +x "$HOME_PITV/.config/labwc/pitv-start.sh"
chown -R "$PITV_USER:$PITV_USER" "$HOME_PITV/.config"

# ---- chromium kiosk policy ---------------------------------------------
# Permission bubbles (camera/mic/location/notifications) are browser chrome, not
# page content — the D-pad injects into the PAGE via CDP and cannot dismiss them,
# so a stuck prompt would trap the kiosk. Hard-deny them by managed policy so the
# prompt never appears. Debian chromium reads /etc/chromium/policies/managed/.
log "Installing chromium kiosk policy (deny camera/mic/geo/notifications)"
install -d -m 0755 /etc/chromium/policies/managed
cat >/etc/chromium/policies/managed/pitv.json <<'JSON'
{
  "VideoCaptureAllowed": false,
  "AudioCaptureAllowed": false,
  "DefaultGeolocationSetting": 2,
  "DefaultNotificationsSetting": 2,
  "DefaultSensorsSetting": 2,
  "DefaultPopupsSetting": 2
}
JSON

# ---- quiet boot ---------------------------------------------------------
log "Quieting the boot (splash, no console text/cursor)"
BOOT=/boot/firmware; [ -d "$BOOT" ] || BOOT=/boot
CMD="$BOOT/cmdline.txt"
if [ -f "$CMD" ] && ! grep -q 'vt.global_cursor_default=0' "$CMD"; then
  cp "$CMD" "$CMD.pitv-bak"
  sed -i 's/$/ quiet loglevel=0 logo.nologo vt.global_cursor_default=0 consoleblank=0/' "$CMD"
fi
CFG="$BOOT/config.txt"
if [ -f "$CFG" ] && ! grep -q 'disable_splash=1' "$CFG"; then
  printf '\n# PiTV\ndisable_splash=1\n' >>"$CFG"
fi

# ---- services -----------------------------------------------------------
log "Enabling NetworkManager + avahi (pitv.local)"
systemctl enable NetworkManager avahi-daemon >/dev/null 2>&1 || true
hostnamectl set-hostname pitv 2>/dev/null || true
systemctl daemon-reload

cat <<EOF

Install complete. Reboot to launch the kiosk:   sudo reboot

After reboot:
  * The TV should boot straight into the PiTV launcher (no login/desktop).
  * SSH in and run:   pitv-pair        # prints a QR to pair your phone
  * Then follow PI_VALIDATION.md to check playback, DRM, RAM, thermal, recovery.

Not included yet: SoftAP Wi-Fi onboarding (your box uses Imager-baked Wi-Fi),
first-run setup UI, and the app-manifest system. Those come after validation.
EOF
