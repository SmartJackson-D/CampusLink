#!/bin/sh
set -eu
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
cd "$(dirname "$0")"
die(){ echo "ERROR: $*" >&2; exit 1; }
[ "$(id -u)" = 0 ] || die 'Run as root on OpenWrt'
[ "$(uname -m)" = aarch64 ] || die 'Requires ARM64 (aarch64)'
[ -x /usr/bin/curl ] || die 'Missing /usr/bin/curl'
[ -x /etc/init.d/rpcd ] && [ -f /etc/rc.common ] && [ -d /www/luci-static/resources/view ] || die 'Needs rpcd + LuCI'
command -v ubus >/dev/null || die 'ubus missing'
sha256sum -c SHA256SUMS || die 'Archive verification failed'
avail=$(df -k / | awk 'END {print $4}')
[ "${avail:-0}" -ge 4096 ] || die 'Need at least 4 MiB writable space'
umask 022
BIN=/usr/libexec/rpcd/campuslink
CMD=/usr/bin/campuslink
INIT=/etc/init.d/campuslink
JS=/www/luci-static/resources/view/campuslink.js
ACL=/usr/share/rpcd/acl.d/luci-app-campuslink.json
MENU=/usr/share/luci/menu.d/luci-app-campuslink.json
REMOVE=/usr/sbin/campuslink-remove
BASE=/etc/campuslink
R=/tmp/campuslink
chmod 755 campuslink
./campuslink list | grep -q '"unlock"' || die 'Binary not supported'
mkdir -p /usr/libexec/rpcd /usr/share/rpcd/acl.d /usr/share/luci/menu.d
[ ! -L "$BASE" ] && [ ! -L "$R" ] || die 'Unsafe directory'
if [ -f "$BASE/installed" ] && [ -f "$BIN" ] && [ ! -L "$BIN" ]; then
 if [ "$(sha256sum "$BIN" | awk '{print $1}')" = "$(sha256sum campuslink | awk '{print $1}')" ]; then
  echo 'Same binary already installed. No changes made.'
  exit 0
 fi
 die 'Existing installation detected. No changes made. Read the migration notes before proceeding.'
fi
for f in "$BASE" "$R" "$BIN" "$CMD" "$INIT" "$JS" "$ACL" "$MENU" "$REMOVE"; do
 [ ! -e "$f" ] && [ ! -L "$f" ] || die "Existing path: $f"
done
rollback(){
 trap - EXIT
 set +e
 echo 'Installation failed. Removing new files.' >&2
 for f in "$BIN" "$INIT" "$ACL" "$MENU" "$JS" "$REMOVE";do rm -f "$f.clnew";done
 sh ./remove.sh --yes
 exit 1
}
cache(){ rm -f /tmp/luci-indexcache /tmp/luci-indexcache.*.json; }
copy_one(){ cp "$1" "$2.clnew" && chmod "$3" "$2.clnew" && mv -f "$2.clnew" "$2"; }
for f in "$BIN" "$INIT" "$ACL" "$MENU" "$JS" "$REMOVE";do
 [ ! -e "$f.clnew" ] && [ ! -L "$f.clnew" ] || die 'Unexpected staging file.'
done
mkdir -m 700 "$BASE"
if ! mkdir -m 700 "$R"; then rmdir "$BASE"; die 'Cannot create runtime directory';fi
trap rollback EXIT
copy_one campuslink "$BIN" 755
ln -s "$BIN" "$CMD"
copy_one init "$INIT" 755
copy_one campuslink.js "$JS" 644
copy_one acl.json "$ACL" 644
copy_one menu.json "$MENU" 644
copy_one remove.sh "$REMOVE" 755
touch "$BASE/installed"
"$INIT" enable
"$INIT" start
i=0
until "$CMD" status | grep -q '"result":"ok"';do
 i=$((i+1)); [ "$i" -lt 10 ] || die 'Worker unavailable'
 sleep 1
done
cache
/etc/init.d/rpcd restart
ubus -t 10 wait_for campuslink || die 'Cannot register LuCI service'
ubus call campuslink status | grep -q '"1.3.0"' || die 'RPC test failed'
for method in timing gateway profile enroll unlock replace forget; do
 ubus -v list campuslink | grep -q "$method" || die "Missing RPC method $method"
done
trap - EXIT
echo 'CampusLink 1.3.0 OK. Use HTTPS LuCI or run campuslink configure over SSH.'
"$CMD" status
