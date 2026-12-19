# Search API on Lightsail: trial notes

In December 2026, the search API ran on an AWS Lightsail instance alongside the Lambda for a day, to see whether an always-on server was worth it. It was benchmarked, then torn down. Lambda's cold starts are real, but not bad enough to justify maintaining a box. These notes are for repeating the exercise, or for doing it for real.

The full implementation is on the `search-lightsail-archive` branch (commit `ceb89bc3`). It has the server changes with tests, the setup script, the box's config files, a `search.js` override, and docs.

## Why

Lambda cold starts were the pain. A cold first search took about 1s, with 642ms inside the search code, against about 200ms warm. A keep-warm ping keeps only one instance warm. Overlapping searches while typing need more than one, because a cancelled browser request doesn't stop the Lambda. Provisioned concurrency costs about $2.20/month per instance. A single always-on Go process handles any concurrency, and keeps its connections to Turbopuffer open.

Options considered:

* **Lightsail** (chosen): $5/month for 512 MB with a public IPv4 address.
* **EC2:** the public IPv4 charge makes it more expensive.
* **Fargate:** needs a load balancer.
* **App Runner:** its future looks uncertain.
* **Cloudflare Workers:** would need a TypeScript rewrite.

The box must have IPv4. Turbopuffer's API has no AAAA record, so the cheaper IPv6-only Lightsail plans can't reach it without a NAT gateway.

## What was built

    browser ── brandur.org/api-next/* ── CloudFront ── https://search.brandur.org/api-next/*
                                         (adds X-Origin-Secret)     Caddy (TLS, rewrites to /api/*)
                                                                    └─ sorg search-serve on 127.0.0.1:8080

**Server** (`search.go`, `modules/ssearch/origin.go`). `sorg search-serve` got some flags. The defaults kept `make dev` unchanged:

* `--host` (default `localhost`) and `--allow-origin` (default `*`). Production passed `--allow-origin=` to turn off CORS, since CloudFront serves the API from the site's origin.
* `--require-origin-secret`: refuse to start unless `SEARCH_ORIGIN_SECRETS` is set, so a misconfigured box fails closed. The secret check (`ssearch.RequireOriginSecret`) compares in constant time against a comma-separated list, so a secret can be rotated without downtime.
* `--keepalive 30s`: calls `hint_cache_warm` while idle, which keeps a connection to Turbopuffer open.

It also shut down gracefully on SIGTERM, with a `/healthz` endpoint that Caddy didn't proxy. Its Turbopuffer client kept up to 16 idle connections for 5 minutes. Go's defaults are 2 connections for 90s, which suits Lambda better because Lambda freezes the process between requests.

**Box.** Debian 13 on the `nano_3_0` plan, with a static IP:

* **Packages:** Caddy came from Debian rather than Caddy's own repository, so `unattended-upgrades` covered it, set to reboot at 09:30 UTC if an update needed it.
* **Service:** systemd ran the binary as an unprivileged `search` user, sandboxed with `ProtectSystem=strict`, `MemoryMax=256M`, and similar settings. Its env file held the read-only Turbopuffer key and the origin secret, owned by `search` with mode 0400.
* **Firewall:** ports 80 and 443 were open to everyone. Port 22 was open only to the operator's IP and Lightsail's browser console (the `lightsail-connect` CIDR alias).
* **Setup:** a launch script only authorized an SSH key. Everything else was done over SSH by an idempotent setup script, which copied the config files and ran a bootstrap script as root. Secrets were piped over SSH stdin, so they never appeared in user data, command lines, or output.

**Deploys.** The box pulled releases, so CI never needed SSH access. `make search-server-deploy` built linux/amd64, uploaded it to a private bucket under `releases/<version>/`, and then wrote `<version> <sha256>` to `current`. Every 30 seconds, a systemd timer on the box ran an updater script:

1. Fetch `current` with `curl --aws-sigv4`. Lightsail has no instance roles, so it used a dedicated IAM user that could only `s3:GetObject` on the bucket.
2. Verify the binary's SHA-256, swap the `/opt/search-api/current` symlink, and restart the server.
3. Check `/healthz`, and run a real `/api/warm` round trip to Turbopuffer.
4. If the checks failed, roll back, and don't retry that version.

Caddy's `lb_try_duration 5s` covered the restart. Deploys worked unattended within 30 seconds.

**Testing side by side.** CloudFront got a second origin, pointing at `search.brandur.org` with the `X-Origin-Secret` custom header. It routed a separate `/api-next/*` behavior there, using the same cache policy and origin request policy as `/api/*`. Caddy rewrote `/api-next/` to `/api/`, so the handler was unchanged. `search.js` took `?search_api=next` (remembered in localStorage) to point the page at `/api-next`, and `?search_api=default` to switch back. It accepted only those fixed values, so a link couldn't point someone's searches at an arbitrary server.

## Results

The benchmarks ran from a laptop through CloudFront, with every query uncached. Times are in ms. "Client" is the full round trip. "Server" is the API's own `timing.total_ms`.

| Scenario | Path | Client median | Client p90 | Server median | Server p90 |
|---|---|---|---|---|---|
| One search at a time (n=30 each) | Lambda | 266 | 367 | 67 | 126 |
| | Lightsail | 243 | 487 | 59 | 268 |
| 6 bursts of 5 concurrent searches, 20s apart (n=30 each) | Lambda | 363 | 1240 | 79 | 1013 |
| | Lightsail | 287 | 415 | 67 | 240 |

* **One search at a time, they're equal.** The medians are within noise. The tails on both paths come from Turbopuffer's own server time occasionally spiking to 0.7 to 1.3s, not from the host.
* **Concurrency is where the box wins.** In the Lambda's first two bursts, single searches took 0.9 to 2.1s, while extra instances started. The box stayed between 210 and 450ms.
* **A new connection to Turbopuffer is cheap.** It took 24 to 35ms from the box, after a restart. Most of the Lambda's cold start is the instance starting, not connecting.

The verdict was that the box helps mostly with bursts of overlapping searches, which mostly happen while typing. That wasn't worth $5/month plus the upkeep of a server. Cheaper ways to address the same thing within Lambda include more debouncing in `search.js`, or provisioned concurrency of 1 to 2.

## Gotchas

* **Lightsail has no ARM.** Its plans don't specify an architecture, and the instances are x86_64. Build for `GOOS=linux GOARCH=amd64`. Sorg builds statically with `CGO_ENABLED=0`, at 15 MB.
* **brandur.org's DNS is on Cloudflare**, not Route 53. The account holding the zone needs `CLOUDFLARE_ACCOUNT_ID` set for the `cf` CLI, because the login can see more than one account. The origin's record must be DNS-only (grey cloud), because CloudFront connects directly and Caddy's HTTP challenge needs to reach the box. Cloudflare limits record comments to 100 characters.
* **Changing a query parameter doesn't bypass the cache.** The `brandur-org-search-cache` policy keys only on `q`, `types`, and `mode`. Adding `&nonce=...` still hits CloudFront's cache. To benchmark uncached, vary `q`, for example by appending a random token.
* **CloudFront overwrites viewer headers** that have the same name as an origin's custom header. A forged `X-Origin-Secret` sent to brandur.org was replaced with the real one, as expected.
* **"Deployed" doesn't mean every edge is updated.** Right after `aws cloudfront wait distribution-deployed` returned, some requests still went to the removed origin, for about a minute.
* **Compare like with like.** The first benchmark was wrong because the Lambda had been deployed from a newer master than the box, which included a change that cut Turbopuffer's query time by about 100ms. Build both from the same commit, and check that `timing.requests[0]` has the same fields on both paths.
* **Debian 13's Caddy is 2.6.** Its Caddyfile parser needs a snippet defined before the `import` that uses it.
* **The server stayed small.** It used about 20 MB of RSS, with about 120 MB used on the 512 MB box including Caddy. A 512 MB swapfile covered spikes from apt.

## Teardown checklist

Everything the trial created, all of which was removed:

* The `/api-next/*` behavior and the `brandur-org-search-lightsail` origin on distribution `E2D97SPIHRBCUA`.
* The Lightsail instance `brandur-org-search` and its static IP `brandur-org-search-ip`. A static IP is billed once it's detached, so release it.
* The `search.brandur.org` A record in Cloudflare.
* The S3 bucket `brandur-org-search-releases`.
* The IAM user `brandur-org-search-server`, with its access key and inline policy.
* The `publish-search-releases` inline policy on CI's `brandur-org-user`.
* The box's entry in the operator's SSH known_hosts.
