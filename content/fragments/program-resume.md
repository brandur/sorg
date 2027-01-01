+++
hook = "My new MacBook has had four kernel panics in three weeks. Rex brings Claude back after each one, and with a short script and a trust rule, it now brings back my own programs too."
published_at = 2026-12-26T09:27:45-06:00
title = "Using the Program Resume Protocol (OSC 7577) in your own programs"
+++

If you've been using [Rex](https://www.superlogical.com/rex), you might've noticed a neat feature when your computer restarts. When you reopen Rex, it'll recover not only your sessions, tabs, and panes and the directories they were in, but if you had Claude sessions running, they're reopened and restored to exactly the state they were in before the restart.

This is the [Program Resume Protocol (OSC 7577)](https://www.superlogical.com/rex/docs/build/program-resume), an open, terminal-agnostic escape sequence specification that lets a program tell its parent terminal how to relaunch it after a restart, crash, or update.

My brand-new MBP has had four overnight kernel panics since I got it ~3 weeks ago (really great stuff, Apple). Between that and the OS security patches we're getting on a weekly cadence, I've had ample need for this feature. And as nice as it is to have Claude restart where it left off, my immediate thought was: why not bring program resume to my own programs?

I run a development loop for [this static site](https://github.com/brandur/sorg) 24/7. I run `make dev` and it starts an fsnotify watch loop that rebuilds on file changes, and a search API proxy that sends searches up to [Turbopuffer](https://turbopuffer.com/) with an API key. I had Claude add one additional step when it starts:

``` make
.PHONY: dev
dev:
	scripts/report_program_resume.sh "$$PPID" make dev; \
	unset OSC7577_TOKEN; \
	...
```

In `scripts/report_program_resume.sh` we have more or less the simplest possible implementation of OSC 7577:

``` bash
#!/bin/bash

#
# Tells the terminal how to start a program again after the
# terminal restarts (after a crash or reboot, say), using Program
# Resume protocol (OSC 7577):
#
#     https://www.superlogical.com/rex/docs/build/program-resume.md
#
# Takes the PID of the process to resume and the command that
# starts it again:
#
#     scripts/report_program_resume.sh "$PPID" make dev
#
# Terminals that support the protocol set OSC7577_TOKEN, which is
# also required. The script no-ops if unset.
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

# Write to the terminal directly in case output is redirected. It's
# fine if there isn't one.
printf '\033]7577;%s:mac=%s\033\\' "$body" "$mac" 2>/dev/null >/dev/tty || true
```

Rex injects an opaque `OSC7577_TOKEN` into each pane. It's a program's job to take the combination of its parent's PID, current time, argv (e.g. `make dev`), and current working directory, then send that packet along with a MAC of the same information plus `OSC7577_TOKEN` to Rex through escape sequence `\033]7577`.

Now Rex knows what program to rerun on restart, along with proof that it held the token Rex injected. The `Makefile` runs `unset OSC7577_TOKEN` afterwards as an additional precaution that no other subprogram tries to set a program resume.

That's almost enough, but there's one more step. The resume command is treated by a parent terminal as a _hint_ rather than a requirement. It may or may not be acted on depending on the terminal's judgement.

Claude is specially blessed out of the box by Rex to be allowed to rerun. Your programs won't have the same privilege, so you'll need to add a trust rule to `~/.config/rex/init.lua` telling Rex to allow the restart:

``` lua
rex.set("resume.trust.sorg", {
  command = { "make", "dev" },
  dir = "~/Documents/projects/sorg",
})
```

There's something about seeing your terminal boot back up exactly where it left off, with all your programs back exactly where they were. After two decades of dunce-level terminal intelligence, what a delight.
