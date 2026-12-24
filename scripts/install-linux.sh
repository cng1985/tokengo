#!/bin/sh
set -eu
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] && [ -d /run/systemd/system ] || { echo '请在 systemd 主机以 root 执行' >&2; exit 1; }
case "$(uname -m)" in x86_64) platform=linux/amd64;; aarch64) platform=linux/arm64;; *) exit 1;; esac
sha256sum -c SHA256SUMS
grep -Fx "$platform" VERSION >/dev/null
test -s configs/application.yaml && test -s configs/application-pro.yaml || exit 1
chmod 755 tokengo tokengo.sh
./tokengo --version
root=/opt/tokengo
unit=/etc/systemd/system/tokengo.service
[ "$(pwd -P)" != "$root" ] || { echo '请从独立解压目录安装' >&2; exit 1; }
state=$(systemctl show tokengo.service -p LoadState --value)
case "$state" in
  loaded)
    [ "$(systemctl show tokengo.service -p WorkingDirectory --value)" = "$root" ] || exit 1
    systemctl stop tokengo.service;;
  not-found) sh tokengo.sh stop;;
  *) exit 1;;
esac
getent passwd tokengo >/dev/null || useradd --system --home-dir /var/lib/tokengo --shell /usr/sbin/nologin tokengo
install -d -m 755 "$root"
install -d -m 750 -o root -g tokengo "$root/configs"
install -d -m 700 -o tokengo -g tokengo /var/lib/tokengo
for f in configs/application*.yaml; do
  if [ ! -e "$root/$f" ]; then install -m 640 -o root -g tokengo "$f" "$root/$f"; fi
done
for f in tokengo tokengo.sh; do
  if [ -f "$root/$f" ]; then cp -p "$root/$f" "$root/$f.previous"; fi
  install -m 755 "$f" "$root/$f.new"
  mv "$root/$f.new" "$root/$f"
done
if [ -f "$unit" ]; then cp -p "$unit" "$unit.previous"; fi
cat > "$unit" <<'UNIT'
[Unit]
Description=TokenGo
After=network-online.target
[Service]
User=tokengo
Group=tokengo
WorkingDirectory=/opt/tokengo
ExecStart=/opt/tokengo/tokengo
Environment=APP_DATA_DIR=/var/lib/tokengo APP_PROFILE=pro
EnvironmentFile=-/etc/tokengo.env
Restart=on-failure
TimeoutStopSec=45
UMask=0077
NoNewPrivileges=true
[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
if [ "$state" = loaded ]; then systemctl restart tokengo.service; else systemctl enable --now tokengo.service; fi
curl --retry 10 --retry-delay 1 --retry-connrefused --max-time 3 -fsS "${READY_URL:-http://127.0.0.1:8080/health/ready}"
systemctl is-active tokengo.service
