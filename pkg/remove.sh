#!/bin/sh
set -eu
[ "$(id -u)" = 0 ] || exit 1
[ "${1:-}" = --yes ] || { echo 'This removes all CampusLink settings. To confirm: campuslink-remove --yes';exit 1; }
if [ -x /etc/init.d/campuslink ]; then
 /etc/init.d/campuslink stop || true
 /etc/init.d/campuslink disable || true
fi
rm -f /usr/bin/campuslink /usr/libexec/rpcd/campuslink /etc/init.d/campuslink /usr/share/rpcd/acl.d/luci-app-campuslink.json /usr/share/luci/menu.d/luci-app-campuslink.json /www/luci-static/resources/view/campuslink.js
for d in /etc/campuslink /tmp/campuslink; do
 if [ -d "$d" ] && [ ! -L "$d" ]; then
  rm -f "$d/account" "$d/enabled" "$d/lock" "$d/state" "$d/installed" "$d/vault" "$d/timing.json" "$d/portal.json" "$d"/.sealed-* "$d/control.sock" "$d/worker.lock" "$d"/.new-*
  rmdir "$d" 2>/dev/null || true
 fi
done
rm -f /tmp/luci-indexcache /tmp/luci-indexcache.*.json
/etc/init.d/rpcd restart
rm -f /usr/sbin/campuslink-remove
echo 'CampusLink removed. Current campus session left unchanged.'
