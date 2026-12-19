#!/usr/bin/env bash
#
# Configures a Debian 13 Lightsail instance to run the search API. Run as root
# on the box by scripts/search_lightsail_setup.sh, from a directory holding
# the other files in scripts/search_lightsail. Safe to rerun; it reapplies the
# config. Secrets aren't handled here; the setup script installs them.
#

set -euo pipefail

SRC=$(cd "$(dirname "$0")" && pwd)
export DEBIAN_FRONTEND=noninteractive

#
# Swap. The 512 MB plan is plenty for the server and Caddy, but apt can spike.
#

if [ ! -f /swapfile ]; then
    fallocate -l 512M /swapfile
    chmod 600 /swapfile
    mkswap /swapfile
    swapon /swapfile
    echo '/swapfile none swap sw 0 0' >> /etc/fstab
fi

#
# Packages. Caddy comes from Debian rather than Caddy's own repository so
# that unattended-upgrades covers its security updates too.
#

apt-get update
apt-get -y upgrade
apt-get install -y --no-install-recommends caddy ca-certificates curl unattended-upgrades

#
# Unattended security updates, rebooting at 09:30 UTC if one needs it (e.g. a
# kernel update). The search API is back within seconds of boot.
#

cat > /etc/apt/apt.conf.d/20auto-upgrades <<'EOF'
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
APT::Periodic::AutocleanInterval "7";
EOF
cat > /etc/apt/apt.conf.d/52search-api-unattended-upgrades <<'EOF'
Unattended-Upgrade::Automatic-Reboot "true";
Unattended-Upgrade::Automatic-Reboot-Time "09:30";
Unattended-Upgrade::Remove-Unused-Dependencies "true";
EOF

#
# SSH: keys only. (Lightsail's firewall also limits who can reach port 22.)
#

cat > /etc/ssh/sshd_config.d/50-search-api.conf <<'EOF'
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
EOF
sshd -t
systemctl reload ssh

#
# The search API: an unprivileged system user, and directories for releases
# and config.
#

if ! id search >/dev/null 2>&1; then
    useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin search
fi
install -d -o root -g root -m 0755 /opt/search-api /opt/search-api/releases
install -d -o root -g root -m 0755 /etc/search-api

install -m 0644 "${SRC}/search-api.service" /etc/systemd/system/search-api.service
install -m 0644 "${SRC}/search-api-update.service" /etc/systemd/system/search-api-update.service
install -m 0644 "${SRC}/search-api-update.timer" /etc/systemd/system/search-api-update.timer
install -m 0755 "${SRC}/search-api-update.sh" /usr/local/bin/search-api-update

systemctl daemon-reload
systemctl enable search-api.service
# Restart the server in case its unit changed, if it's already deployed.
systemctl try-restart search-api.service
if [ -f /etc/search-api/updater.env ]; then
    systemctl enable --now search-api-update.timer
fi

#
# Caddy
#

install -m 0644 "${SRC}/Caddyfile" /etc/caddy/Caddyfile
caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
systemctl enable caddy
systemctl reload-or-restart caddy

echo "Bootstrap complete"
