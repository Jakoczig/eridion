#!/bin/sh
# Looks at what is published, once a day and without any key: are the
# signatures right, is every package complete, does a date come near? Exit
# codes: 0 good, 3 a date is near, other: something is wrong. A result other
# than 0 raises the alert (eridion-check.service).
set -eu
tool=/usr/local/lib/eridion-release/eridion-release
repository=/srv/eridion-release/site/updates
root=${ERIDION_ROOT:?}

if [ ! -e "$repository/metadata/timestamp.json" ]; then
  echo "No update repository is published yet."
  exit 0
fi
code=0
"$tool" status --repository "$repository" --root "$root" || code=$?
"$tool" verify --repository "$repository" --root "$root" || exit 1
used=$(df --output=pcent /srv/eridion-release | tail -1 | tr -dc 0-9)
if [ "$used" -ge 90 ]; then
  echo "The disk is $used % full."
  exit 1
fi
exit "$code"
