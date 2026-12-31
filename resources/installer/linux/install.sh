#!/bin/sh
# Installs ERIDION for the current user. Nothing is written outside your home
# folder and administrator rights are not needed, or wanted.
#
#   ./install.sh                 install, repair or upgrade
#   ./install.sh --check         only check this system
#   ./install.sh --to FOLDER     another place than ~/.local/opt/eridion
#   ./install.sh --allow-older   replace a newer version
#   ./install.sh --replace-development   replace a 2.2.0 development build
#
# Remove it again with: ~/.local/opt/eridion/eridion-launcher --uninstall
set -eu

here=$(CDPATH="" cd -- "$(dirname -- "$0")" && pwd)
payload="$here/payload"
target="${HOME:?}/.local/opt/eridion"
check_only=no
older=

while [ $# -gt 0 ]; do
  case $1 in
    --check) check_only=yes ;;
    --allow-older) older=--allow-older ;;
    --replace-development) older=--replace-development ;;
    --to) [ $# -ge 2 ] || { echo "--to needs a folder" >&2; exit 2; }; target=$2; shift ;;
    -h|--help) sed -n '2,12s/^# \{0,1\}//p' "$0"; exit 0 ;;
    *) echo "Unknown option $1. See ./install.sh --help" >&2; exit 2 ;;
  esac
  shift
done

if [ "$(id -u)" = 0 ]; then
  echo "Run this as yourself, not as root: ERIDION is installed for one user." >&2
  exit 2
fi
if [ "$(uname -s)" != Linux ] || [ "$(uname -m)" != x86_64 ]; then
  echo "This package is for 64-bit (x86-64) Linux." >&2
  exit 5
fi

# What the program itself says it needs from the system.
missing=$(LC_ALL=C ldd "$payload/eridion" 2>&1 | sed -n 's/^[[:space:]]*\([^ ]*\) => not found.*/\1/p' | sort -u || true)
old=$(LC_ALL=C ldd "$payload/eridion" 2>&1 | grep -o 'GLIBC_[0-9.]*. not found' | sort -u || true)
if [ -n "$old" ]; then
  echo "This distribution's C library is too old for ERIDION. It needs Ubuntu 24.04, Debian 13, Fedora 40 or something as recent." >&2
  exit 5
fi
if [ -n "$missing" ]; then
  echo "ERIDION needs GTK 4 and WebKitGTK 6.0. Missing:" >&2
  echo "$missing" | sed 's/^/  /' >&2
  # shellcheck source=/dev/null
  . /etc/os-release 2>/dev/null || true
  case " ${ID:-} ${ID_LIKE:-} " in
    *" debian "*|*" ubuntu "*) hint="sudo apt install libgtk-4-1 libwebkitgtk-6.0-4" ;;
    *" fedora "*|*" rhel "*) hint="sudo dnf install gtk4 webkitgtk6.0" ;;
    *" arch "*) hint="sudo pacman -S gtk4 webkitgtk-6.0" ;;
    *" suse "*|*" opensuse "*) hint="sudo zypper install libgtk-4-1 libwebkitgtk-6_0-4" ;;
    *) hint= ;;
  esac
  [ -z "$hint" ] || echo "Your distribution provides them: $hint" >&2
  exit 5
fi

# WebKit isolates web content with user namespaces. Ubuntu 24.04 and later
# let only programs with an AppArmor profile use them.
restricted=$(cat /proc/sys/kernel/apparmor_restrict_unprivileged_userns 2>/dev/null || echo 0)
if [ "$restricted" = 1 ] && [ ! -e /etc/apparmor.d/eridion ]; then
  cat <<NOTE

This system lets only programs with an AppArmor profile isolate web content.
Without one ERIDION's window may stay empty or not open. An administrator can
allow it once, for this program only:

  sudo install -m 644 "$here/eridion.apparmor" /etc/apparmor.d/eridion
  sudo sed -i "s|@PROGRAM@|$target/app/eridion|" /etc/apparmor.d/eridion
  sudo apparmor_parser -r /etc/apparmor.d/eridion

ERIDION itself never needs administrator rights.

NOTE
fi

if [ "$check_only" = yes ]; then
  echo "This system can run ERIDION."
  exit 0
fi

cat "$here/notice.txt"
echo

mkdir -p "$(dirname -- "$target")"
code=0
"$payload/launcher/eridion-launcher" --install-from "$payload" --to "$target" --integrate $older || code=$?
if [ "$code" = 6 ]; then
  # A development build with the inherited number 2.2.0 is installed.
  if [ -t 0 ]; then
    printf 'Replace the development build? Your settings and data are kept. [Y/n] '
    read -r answer
    case $answer in
      ""|y|Y|yes|Yes) exec "$payload/launcher/eridion-launcher" --install-from "$payload" --to "$target" --integrate --replace-development ;;
    esac
    echo "ERIDION was not changed."
  else
    echo "Run ./install.sh --replace-development to replace it. Your settings and data are kept."
  fi
fi
exit "$code"
