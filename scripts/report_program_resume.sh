#!/bin/bash

#
# Tells the terminal how to start a program again after the terminal restarts
# (after a crash or reboot, say), using the Program Resume protocol (OSC 7577):
#
#     https://www.superlogical.com/rex/docs/build/program-resume.md
#
# Takes the PID of the process to resume, followed by the command that starts
# it again, which runs in the current directory:
#
#     scripts/report_program_resume.sh "$PPID" make dev
#
# Terminals that support the protocol (like Rex) set OSC7577_TOKEN, and this
# does nothing elsewhere. The terminal drops the report when the process exits.
#

set -euo pipefail

if [[ -z "${OSC7577_TOKEN:-}" ]]; then
    exit 0
fi

pid="$1"
shift

b64() {
    printf '%s' "$1" | base64 | tr -d '\n'
}

argv=""
for arg in "$@"; do
    argv="${argv:+$argv,}$(b64 "$arg")"
done

body="pid=$pid:time=$(date +%s):argv=$argv:cwd=$(b64 "$PWD")"
mac=$(printf '%s:%s' "$body" "$OSC7577_TOKEN" | shasum -a 256 | cut -d ' ' -f 1)

# Write to the terminal directly in case output is redirected. It's fine if
# there isn't one.
printf '\033]7577;%s:mac=%s\033\\' "$body" "$mac" 2>/dev/null >/dev/tty || true
