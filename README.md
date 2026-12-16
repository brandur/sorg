# sorg [![Build Status](https://github.com/brandur/sorg/workflows/sorg%20CI/badge.svg)](https://github.com/brandur/sorg/actions)

A Go-based build script that compiles my [personal website][brandur]. This is
the site's second incarnation, with the original being [a Ruby/Sintra
stack][org] (sorg = "static org").

The site deploys automatically from its CI build with GitHub Actions as changes
are committed to the master branch.

## Clone

``` sh
git clone https://github.com/brandur/sorg.git
```

## Build

Install Go 1.9+ and [direnv][direnv], then:

``` sh
cp .envrc.sample .envrc

direnv allow

# Run an initial build of the site, look for build output in public/.
make build

# Build the site, serve it on localhost:5002, and rebuild when content changes.
# Also runs the local search API and keeps a development search index in sync
# (see docs/search.md), which needs TURBOPUFFER_API_KEY with write access.
make dev
```

The project can be deployed to s3 using:

``` sh
pip install awscli

export AWS_ACCESS_KEY_ID=...
export AWS_SECRET_ACCESS_KEY=...
export S3_BUCKET=...
make deploy
```

Photos aren't stored in Git. `make dev` downloads any that
are missing in the background (see [photographs](docs/photographs.md)).
To fetch them all from the S3 cache up front instead (requires
AWS credentials):

``` sh
make photographs-download
```

## Development

Run the entire lifecycle like in CI:

``` sh
make
```

Run the test suite:

``` sh
make test
```

Run a single package's test suite or single test:

``` sh
go test ./markdown
go test ./markdown -run TestCollapseHTML
```

Get more verbose output while running tests:

```
go test -v ./markdown
```

[brandur]: https://brandur.org
[direnv]: https://direnv.net/
[org]: https://github.com/brandur/org

<!--
# vim: set tw=79:
-->
