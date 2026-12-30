#!/bin/sh
# Prepares the release folders and the renewal service in ERIDION's container
# (CT 111). Run it as root in the container, from a reviewed checkout or copy
# of this folder:
#
#   ./setup.sh --tool ERIDION-RELEASE [--dry-run]
#
# It creates folders, one user without a login, and service units. It creates
# no key, copies no release, starts and enables nothing, and does not touch
# the web server's configuration or any other part of the website. Running it
# again changes nothing but the tool and the units. docs/release/ct111.md has
# the steps before and after.
set -eu
umask 022

here=$(CDPATH="" cd -- "$(dirname -- "$0")" && pwd)
base=/srv/eridion-release
config=/etc/eridion-release
library=/usr/local/lib/eridion-release
user=eridion-renew
web=www-data
tool=
run=

while [ $# -gt 0 ]; do
  case $1 in
    --tool) [ $# -ge 2 ] || { echo "--tool needs a file" >&2; exit 2; }; tool=$2; shift ;;
    --dry-run) run="echo" ;;
    *) sed -n '2,15s/^# \{0,1\}//p' "$0" >&2; exit 2 ;;
  esac
  shift
done
[ -n "$tool" ] && [ -x "$tool" ] || { echo "--tool needs the eridion-release program of a reviewed commit" >&2; exit 2; }
[ -n "$run" ] || [ "$(id -u)" = 0 ] || { echo "Run this as root (or with --dry-run)." >&2; exit 2; }
getent group "$web" > /dev/null || { echo "The web server's group $web does not exist here." >&2; exit 1; }

if ! getent passwd "$user" > /dev/null; then
  $run useradd --system --user-group --home-dir /nonexistent --no-create-home --shell /usr/sbin/nologin "$user"
fi

# What the web server serves. It can read it and change nothing.
$run install -d -m 755 "$base" "$base/site" "$base/site/releases" "$base/site/updates" "$base/site/updates/targets"
# The only place the renewal service can write to.
$run install -d -m 755 -o "$user" -g "$user" "$base/site/updates/metadata"
# Staging is readable for the web server only; uploads for root only.
$run install -d -m 750 -g "$web" "$base/staging"
$run install -d -m 700 "$base/incoming"
# The two renewal keys, a passphrase for each, and the trust root.
$run install -d -m 700 "$config"

# The mark is also the lock of everything that writes there: an existing one
# is never replaced, because a new file would be another lock.
mark() {
  if [ -e "$1/.eridion-release-target" ]; then return; fi
  if [ -n "$run" ]; then echo "mark $1 as $2"; else echo "$2" > "$1/.eridion-release-target"; fi
}
mark "$base/site" production
mark "$base/staging" staging

$run install -d -m 755 "$library"
$run install -m 755 "$tool" "$library/eridion-release"
$run install -m 755 "$here/check.sh" "$library/check"
if [ ! -e "$config/alert" ]; then $run install -m 755 "$here/alert.sh" "$config/alert"; fi
for unit in "$here"/systemd/*; do $run install -m 644 "$unit" /etc/systemd/system/; done
$run systemctl daemon-reload

echo "Prepared. Nothing is started or served yet; go on with docs/release/ct111.md."
