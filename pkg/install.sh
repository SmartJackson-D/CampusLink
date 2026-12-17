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
upgrade=0
digest(){ sha256sum "$1" | awk '{print $1}'; }
if [ -f "$BASE/installed" ] && [ ! -L "$BASE/installed" ]; then
 [ -L "$CMD" ] && [ "$(readlink "$CMD")" = "$BIN" ] || die 'Unexpected CampusLink command path'
 for f in "$BIN" "$INIT" "$JS" "$ACL" "$MENU" "$REMOVE"; do
  [ -f "$f" ] && [ ! -L "$f" ] || die "Unexpected installed file: $f"
 done
 if [ "$(digest "$BIN")" = "$(digest campuslink)" ]; then
  echo 'Same binary already installed. No changes made.'
  exit 0
 fi
 # Only the published 1.3.0 ARM64 package shares this upgrade path.
 [ "$(digest "$BIN")" = f0bc3f96af15197684773b76cc213e153042952120eff3f2d2799abe8fe6f551 ] &&
 [ "$(digest "$JS")" = 20a4cb82434bdce5b4115371ce4f563b2f7203410bef55ba149c16d12e1e6e59 ] ||
  die 'Expected original 1.3.0 ARM64 files. No changes made.'
 for f in "$INIT:init" "$ACL:acl.json" "$MENU:menu.json" "$REMOVE:remove.sh";do
  [ "$(digest "${f%:*}")" = "$(digest "${f#*:}")" ] || die 'Modified integration files. No changes made.'
 done
 upgrade=1
else
 for f in "$BASE" "$R" "$BIN" "$CMD" "$INIT" "$JS" "$ACL" "$MENU" "$REMOVE";do
  [ ! -e "$f" ] && [ ! -L "$f" ] || die "Existing path: $f"
 done
fi
cache(){ rm -f /tmp/luci-indexcache /tmp/luci-indexcache.*.json; }
rollback(){
 trap - EXIT
 set +e
 for f in "$BIN" "$INIT" "$ACL" "$MENU" "$JS" "$REMOVE";do rm -f "$f.clnew";done
 if [ "$upgrade" = 1 ];then
  echo 'Upgrade failed. Restoring 1.3.0. Unlock again after restart.' >&2
  "$INIT" stop
  for f in "$BIN" "$JS";do
   if [ "$f.clprev" -ef "$f" ];then rm -f "$f.clprev";else mv -f "$f.clprev" "$f";fi
  done
  cache
  "$INIT" start
  /etc/init.d/rpcd restart
 else
  echo 'Installation failed. Removing new files.' >&2
  sh ./remove.sh --yes
 fi
 exit 1
}
copy_one(){ cp "$1" "$2.clnew" && chmod "$3" "$2.clnew" && mv -f "$2.clnew" "$2"; }
for f in "$BIN" "$INIT" "$ACL" "$MENU" "$JS" "$REMOVE";do
 [ ! -e "$f.clnew" ] && [ ! -L "$f.clnew" ] || die 'Unexpected staging file.'
done
if [ "$upgrade" = 1 ];then
 # Back up both files on their own filesystems. Never remove the vault on upgrade.
 for f in "$BIN" "$JS";do
  [ ! -e "$f.clprev" ] && [ ! -L "$f.clprev" ] || die 'Previous backup exists.'
 done
 ln "$BIN" "$BIN.clprev"
 ln "$JS" "$JS.clprev" || { rm -f "$BIN.clprev"; die 'Cannot back up UI'; }
 trap rollback EXIT
 "$INIT" stop
else
 mkdir -m 700 "$BASE"
 if ! mkdir -m 700 "$R"; then rmdir "$BASE"; die 'Cannot create runtime directory';fi
 trap rollback EXIT
 ln -s "$BIN" "$CMD"
 copy_one init "$INIT" 755
 copy_one acl.json "$ACL" 644
 copy_one menu.json "$MENU" 644
 copy_one remove.sh "$REMOVE" 755
 touch "$BASE/installed"
 "$INIT" enable
fi
copy_one campuslink "$BIN" 755
copy_one campuslink.js "$JS" 644
"$INIT" start
i=0
until "$CMD" status --json | grep -q '"result":"ok".*"version":"1.3.1"';do
 i=$((i+1)); [ "$i" -lt 10 ] || die 'Worker unavailable'
 sleep 1
done
cache
/etc/init.d/rpcd restart
ubus -t 10 wait_for campuslink || die 'Cannot register LuCI service'
ubus call campuslink status | grep -q '"1.3.1"' || die 'RPC test failed'
for method in timing gateway profile enroll unlock replace forget history check;do
 ubus -v list campuslink | grep -q "$method" || die "Missing RPC method $method"
done
trap - EXIT
if [ "$upgrade" = 1 ];then
 rm -f "$BIN.clprev" "$JS.clprev"
 echo 'CampusLink 1.3.1 OK. Settings preserved. Use 5 Unlock for an existing encrypted account.'
else
 echo 'CampusLink 1.3.1 OK. Use HTTPS LuCI or run campuslink configure over SSH.'
fi
"$CMD" status --text
