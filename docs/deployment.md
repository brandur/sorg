# Deployment

S3 buckets:

* `brandur.org`: Production deployment. Connected via CloudFront to
  [brandur.org](https://brandur.org).
* `brandur.org-dev`: Development deployment that includes drafts.

CloudFront:

* `E2D97SPIHRBCUA`: Production. Points to S3 bucket `brandur.org`.
* `E10YZYIAIS23JX`: Development. Points to S3 bucket `brandur.org-dev`.

IAM:

* `brandur-org-policy` (policy): Policy that allows read/write access to the S3
  buckets listed above.
* `brandur-org-user` (user): User with `brandur-org-policy` attached. Owner of
  the credentials encrypted in `.travis.yml`.

## CI

Every push to master is deployed by GitHub Actions
(`.github/workflows/ci.yaml`). It's set up to be fast:

* **Deploys don't wait to start.** `deploy_dev` and
  `deploy_prod` build the site while the checks run, then
  wait for them to succeed (`scripts/wait_for_jobs.sh`)
  before changing anything. That's instead of `needs`, which
  would only start them afterwards. So anything that writes
  to S3 or elsewhere has to go after "Wait for checks", and a
  new check has to be added to the jobs that it waits for.
* **Uploads happen at once.** `make deploy` uploads CSS and
  JavaScript first, then everything else in parallel, as
  `deploy-*` targets.
* **The repository is cached.** It's mostly images, so jobs
  that need them start from a `.git` directory that's cached
  once a week, and only fetch what's changed since. Jobs that
  don't need them leave them out with `sparse-checkout`.
* **Tools are cached.** ImageMagick and the like are
  downloaded again when the runner's image is updated
  (`.github/actions/install-image-tools`), and each job has a
  cache of compiled Go packages
  (`.github/actions/install-go`) that lasts until `go.mod`
  or `go.sum` changes.

## Caching

`make deploy` sets a `Cache-Control` on each object, which
CloudFront and browsers both follow. The times are at the top
of the deploy section in the `Makefile`:

| What | Browsers keep it for |
| --- | --- |
| CSS and JavaScript | a year, and never check for changes (`immutable`) |
| Fonts | a year |
| Photographs and videos | 30 days |
| Images (`/assets/images/`) | a day |
| HTML, feeds, and `robots.txt` | an hour |

**CSS and JavaScript** are at `/assets/<Release>/`, where
`Release` is a hash of all of them, worked out by each `sorg
build` (`version.go`). A change to any of them gives them
all new URLs, and there's nothing to bump by hand. They're
uploaded before HTML so that no page links to a version that
isn't there yet, and old versions stay in the bucket for
pages that are still cached. They're small, so nothing
deletes them. Don't expire them by age with an S3 lifecycle
rule: a version is only uploaded once, so if CSS hadn't
changed in a while, that would delete the live one. `sorg loop` uses
`/assets/dev/`, and has browsers check for changes instead.

**Everything else keeps its URL when it changes**, so
someone who's already seen a photo can keep seeing the old
one for 30 days, or a year for a font. Invalidating
CloudFront doesn't help, because the copy is in their
browser. To replace one, give it a new name and change what
refers to it. Images are only kept for a day because art that
scripts generate, like the themes', `/crying`'s, and
`/lies`'s, is often remade under the same name. (A replacement
that's exactly the same size in bytes isn't even uploaded,
because deploys compare files by size.)

**After changing a cache time**, run `make assets-recache
S3_BUCKET=brandur.org`. Deploys skip files that are already
in S3, so they'd otherwise keep their old header. It copies
each object onto itself with the new one
(`scripts/recache_assets.sh`). Add `AWS_CLI_FLAGS=--dryrun`
to see what it would do. CloudFront keeps serving the old
header until its own copy expires, or is invalidated with
`make invalidate`.

Longer caching also hides some returning visitors from
`/stats`. See "Kinds of visitor" in `docs/stats.md`.
