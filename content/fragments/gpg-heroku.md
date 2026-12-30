+++
hook = "The Heroku CLI works with an encrypted `.netrc.gpg` out of the box. The netrc gem that it uses to read the file will check for one, and shell out to GPG to decrypt it."
published_at = 2014-12-11T21:53:11Z
title = "GPG + the Heroku CLI"
+++

Luckily, this one is easy, but I figured I'd put a placeholder here just in
case anywhere is curious as to how this works.

The Heroku CLI reads and writes to the same `.netrc` format that Curl uses with
the [netrc gem][netrc]. Support for GPG has been contributed to it in that if a
`.netrc.gpg` is present, it will shell out to GPG to read from it.

[netrc]: https://github.com/heroku/netrc
