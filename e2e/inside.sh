#!/bin/bash
set -euo pipefail
[[ $$ == 1 && $(id -u) == 0 ]] || exit 1
trap "exit 143" TERM
touch /run/ancale-test
if [[ -f /build/ancale.deb ]]; then
    cp /build/reproduce.txt "$OUT/"
    dpkg -i /build/ancale.deb
    unset MYGO_GHOSTTY_VT
    ln -s /usr/bin/ancale /run/ancale
else
    cp /build/ancale /run/ancale
    export MYGO_GHOSTTY_VT=/usr/local/lib/libghostty-vt.so
fi
timeout 5 /run/ancale -version > "$OUT/ancale-version"
if [[ -f /build/ancale.deb ]]; then
    version=$(cat "$OUT/ancale-version")
    [[ -n $version && $version != dev ]]
fi
ip link set lo up
ip link add lab type dummy
ip addr add 192.0.2.1/24 dev lab
ip link set lab up
export HOME=/run/home XDG_RUNTIME_DIR=/run/desktop XDG_CONFIG_HOME=/run/config XDG_CACHE_HOME=/run/cache XDG_STATE_HOME=/run/state XDG_DATA_HOME=/run/data
mkdir -m700 "$HOME" "$XDG_RUNTIME_DIR" /run/tailscale /run/peer
unset DBUS_SESSION_BUS_ADDRESS WAYLAND_DISPLAY HTTP_PROXY HTTPS_PROXY ALL_PROXY http_proxy https_proxy all_proxy
export GTK_IM_MODULE=gtk-im-context-simple GTK_A11Y=none GSK_RENDERER=cairo DISPLAY=:97 GDK_BACKEND=x11 LANG=C.UTF-8 LANGUAGE=en TS_NO_LOGS_NO_SUPPORT=true
Xvfb :97 -screen 0 1200x860x24 -nolisten tcp >/run/x.log 2>&1 &
hs(){ headscale -c e2e/headscale.yaml "$@"; }
{ hs version; tailscaled --version; cat /build/build-info; } > "$OUT/versions"
hs serve >/run/hs.log 2>&1 &
sleep 1
hs users create alice
hs users create bob
hs preauthkeys create -u 2 --reusable -o json > /run/key2
hs preauthkeys create -u 1 --reusable -o json > /run/key
for d in tailscale peer; do
 tailscaled --tun=userspace-networking --socket=/run/$d/tailscaled.sock --statedir=/run/$d --state=/run/$d/ts.state --port=0 > /run/$d.log 2>&1 &
 echo $! > /run/$d.pid
done
sleep 1
dbus-run-session -- python3 e2e/drive.py > "$OUT/result" 2>&1 || { cat "$OUT/result"; exit 1; }
cat "$OUT/result"
