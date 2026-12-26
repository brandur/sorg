# sorg [![Build Status](https://github.com/brandur/sorg/workflows/sorg%20CI/badge.svg)](https://github.com/brandur/sorg/actions)

A Go-based build script that compiles my [personal website][brandur]. This is
the site's second incarnation, with the original being [a Ruby/Sinatra
stack][org] (sorg = "static org").

The site deploys automatically from its CI build with GitHub Actions as changes
are committed to the master branch.

## Clone

``` sh
git clone https://github.com/brandur/sorg.git
```

## Build

Install Go (`go.mod` has the version) and [direnv][direnv], then:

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

Photos aren't stored in Git. `make dev` downloads any that are missing in the
background, with no AWS credentials needed. Making new ones, including the
banners shown when a page is shared, needs ImageMagick (`brew install
imagemagick`). See [photographs](docs/photographs.md).

CI normally takes care of deploying, but a build can also be deployed to S3 by
hand:

``` sh
brew install awscli

export AWS_ACCESS_KEY_ID=...
export AWS_SECRET_ACCESS_KEY=...
export S3_BUCKET=...
export TARGET_DIR=./public
make deploy
```

## Development

Run the tests, linter, and other checks that CI does, then build the site
(needs [golangci-lint][golangci-lint]):

``` sh
make
```

Run the test suite:

``` sh
make test
```

Run a single package's test suite or single test:

``` sh
go test ./modules/markdown
go test ./modules/markdown -run TestRenderFootnotes
```

Get more verbose output while running tests:

``` sh
go test -v ./modules/markdown
```

[brandur]: https://brandur.org
[direnv]: https://direnv.net/
[golangci-lint]: https://golangci-lint.run/
[org]: https://github.com/brandur/org

<!--
# vim: set tw=79:
-->
