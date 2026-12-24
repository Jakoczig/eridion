#!/bin/sh
# Called with the name of a unit that failed. Installed once as
# /etc/eridion-release/alert and never replaced: add the way you want to be
# told, for example a mail or a message to a service you run yourself. Until
# then the failure is in the journal only (journalctl -p err -t eridion-alert).
# It runs without any key.
unit=${1:?}
text="ERIDION release: $unit failed. See: journalctl -u $unit"
logger -p daemon.err -t eridion-alert "$text"
# printf '%s\n' "$text" | mail -s "ERIDION release" root
