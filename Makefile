.PHONY: all
all: clean test vet lint check-dl0 check-gofmt check-headers check-retina build

.PHONY: build
build:
	go run . build

.PHONY: check-d10
check-dl0:
	scripts/check_dl0.sh

.PHONY: check-gofmt
check-gofmt:
	scripts/check_gofmt.sh

.PHONY: check-headers
check-headers:
	scripts/check_headers.sh

.PHONY: check-retina
check-retina:
	scripts/check_retina.sh

.PHONY: clean
clean:
	mkdir -p public/
	rm -f -r public/*

# Cache-Control for each kind of asset, which browsers and CloudFront both
# follow. See "Caching" in docs/deployment.md. Objects that are already in S3
# only get changes to these from `make assets-recache`.

# CSS and JavaScript, whose URLs have a hash of their contents (see version.go).
VERSIONED_CACHE := max-age=31536000, immutable

# Fonts, whose URLs stay the same when they change, so a change to one should
# come with a new name.
FONTS_CACHE := max-age=31536000

# Images in content/images. Shorter because art for themes and the like is often
# remade under the same name.
IMAGES_CACHE := max-age=86400

# Photographs and videos, which also need a new name to change.
PHOTOS_CACHE := max-age=2592000

# Short TTL (in seconds) to set on an object in S3. This is suitable for items
# that are expected to change more frequently like any HTML file.
SHORT_TTL := 3600

# Keeps the output of targets that run at the same time apart. The version of
# Make that comes with macOS doesn't support it.
OUTPUT_SYNC := $(if $(filter output-sync,$(.FEATURES)),--output-sync=target)

S3_CP := aws s3 cp --acl public-read --no-progress $(AWS_CLI_FLAGS)

# `--size-only` because mtimes may vary as they're not preserved by Git. Any
# updates to a static asset are likely to change its size though.
S3_SYNC := aws s3 sync --acl public-read --no-progress --follow-symlinks --size-only $(AWS_CLI_FLAGS)

.PHONY: deploy
deploy: check-target-dir
# Note that AWS_ACCESS_KEY_ID will only be set for builds on the master branch
# because it's stored in GitHub as a secret variable. Secret variables are not
# made available to non-master branches because of the risk of being leaked
# through a script in a rogue pull request.
ifdef AWS_ACCESS_KEY_ID
	aws --version

	@# CSS and JavaScript go before everything else so that pages never link to
	@# a version that isn't there yet. The rest doesn't depend on each other, so
	@# it's uploaded all at once.
	$(MAKE) deploy-versioned-assets
	$(MAKE) -j $(OUTPUT_SYNC) deploy-avif-images deploy-avif-photographs deploy-feeds deploy-fonts \
		deploy-images deploy-indexes deploy-pages deploy-photographs deploy-robots deploy-videos

	@echo "\n=== Setting redirects\n"

	# Set redirects on specific objects. Generally old stuff that I ended up
	# refactoring to live somewhere else. Note that for these to work, S3 web
	# hosting must be on, and CloudFront must be pointed to the S3 web hosting
	# URL rather than the REST endpoint.

	# Redirects are commented out for now. They should already be in place and
	# they're quite slow to run in the build process.
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key glass --website-redirect-location /newsletter
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key mvuss --website-redirect-location /minimum-viable-unit

	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/berlin.atom --website-redirect-location /sequences.atom
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/berlin/001 --website-redirect-location /sequences/001
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/berlin/002 --website-redirect-location /sequences/002
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/berlin/003 --website-redirect-location /sequences/003
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/berlin/004 --website-redirect-location /sequences/004
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/berlin/005 --website-redirect-location /sequences/005
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/berlin/006 --website-redirect-location /sequences/006
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/berlin/007 --website-redirect-location /sequences/007
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/berlin/008 --website-redirect-location /sequences/008
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/berlin/009 --website-redirect-location /sequences/009
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/berlin/010 --website-redirect-location /sequences/010

	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/2020-light.atom --website-redirect-location /sequences.atom
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/2020-light/011 --website-redirect-location /sequences/011
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/2020-light/012 --website-redirect-location /sequences/012
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/2020-light/013 --website-redirect-location /sequences/013
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/2020-light/014 --website-redirect-location /sequences/014
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/2020-light/015 --website-redirect-location /sequences/015
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/2020-light/016 --website-redirect-location /sequences/016
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/2020-light/017 --website-redirect-location /sequences/017
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/2020-light/018 --website-redirect-location /sequences/018
	# aws s3api put-object --acl public-read --bucket $(S3_BUCKET) --key sequences/2020-light/019 --website-redirect-location /sequences/019

else
	# No AWS access key. Skipping deploy.
endif

# The parts of `make deploy`. None of them delete anything, because that could
# remove files that another part uploads even while the bucket is actively in
# use, and because any given build probably doesn't have every photograph.

# Old versions are kept for pages that are still cached.
.PHONY: deploy-versioned-assets
deploy-versioned-assets:
	$(S3_SYNC) $(TARGET_DIR)/assets/ s3://$(S3_BUCKET)/assets/ --cache-control '$(VERSIONED_CACHE)' --exclude '*' --include '*.css' --include '*.js'

# Forces text/html for HTML because we're not using an extension.
#
# Copied rather than synced because a build writes every page again, so a sync
# would upload them all anyway, after taking a while to list the bucket.
.PHONY: deploy-pages
deploy-pages:
	$(S3_CP) $(TARGET_DIR) s3://$(S3_BUCKET)/ --recursive --cache-control max-age=$(SHORT_TTL) --content-type text/html --exclude 'assets*' --exclude 'photographs*' --exclude 'videos*' --exclude '*.atom' --exclude robots.txt

# Lets the AWS CLI detect content type.
.PHONY: deploy-images
deploy-images:
	$(S3_SYNC) $(TARGET_DIR)/assets/ s3://$(S3_BUCKET)/assets/ --cache-control '$(IMAGES_CACHE)' --exclude '*.avif' --exclude '*.css' --exclude '*.js' --exclude 'fonts/*'

# AVIF is new enough that the AWS CLI may not know its content type.
.PHONY: deploy-avif-images
deploy-avif-images:
	$(S3_SYNC) $(TARGET_DIR)/assets/ s3://$(S3_BUCKET)/assets/ --cache-control '$(IMAGES_CACHE)' --exclude '*' --include '*.avif' --content-type image/avif

.PHONY: deploy-fonts
deploy-fonts:
	$(S3_SYNC) $(TARGET_DIR)/assets/fonts/ s3://$(S3_BUCKET)/assets/fonts/ --cache-control '$(FONTS_CACHE)'

.PHONY: deploy-photographs
deploy-photographs:
	$(S3_SYNC) $(TARGET_DIR)/photographs/ s3://$(S3_BUCKET)/photographs/ --cache-control '$(PHOTOS_CACHE)' --exclude '*.avif'

.PHONY: deploy-avif-photographs
deploy-avif-photographs:
	$(S3_SYNC) $(TARGET_DIR)/photographs/ s3://$(S3_BUCKET)/photographs/ --cache-control '$(PHOTOS_CACHE)' --exclude '*' --include '*.avif' --content-type image/avif

.PHONY: deploy-videos
deploy-videos:
	$(S3_SYNC) $(TARGET_DIR)/videos/ s3://$(S3_BUCKET)/videos/ --cache-control '$(PHOTOS_CACHE)'

# Atom feeds, with their proper content type.
.PHONY: deploy-feeds
deploy-feeds:
	$(S3_CP) $(TARGET_DIR) s3://$(S3_BUCKET)/ --recursive --cache-control max-age=$(SHORT_TTL) --content-type application/xml --exclude '*' --include '*.atom'

# This one is a bit tricker to explain, but what we're doing here is
# uploading directory indexes as files at their directory name. So for
# example, 'articles/index.html` gets uploaded as `articles`.
#
# We do all this work because CloudFront/S3 has trouble with index files.
# An S3 static site can have index.html set to indexes, but CloudFront only
# has the notion of a "root object" which is an index at the top level.
#
# We do this during deploy instead of during build for two reasons:
#
# 1. Some directories need to have an index *and* other files. We must name
#    index files with `index.html` locally though because a file and
#    directory cannot share a name.
# 2. The `index.html` files are useful for emulating a live server locally:
#    Golang's http.FileServer will respect them as indexes.
#
# They're copied to a temporary directory under their new names so that one
# command can upload them all, which is much faster than one each. That would
# fail for an index inside another index's directory, but there are none.
.PHONY: deploy-indexes
deploy-indexes:
	set -e; \
	dir="$$(mktemp -d)"; \
	trap 'rm -rf "$$dir"' EXIT; \
	for index in $$(cd $(TARGET_DIR) && find . -mindepth 2 -name index.html); do \
		name="$${index%/index.html}"; \
		mkdir -p "$$dir/$$(dirname "$$name")"; \
		cp "$(TARGET_DIR)/$$index" "$$dir/$$name"; \
	done; \
	$(S3_CP) "$$dir" s3://$(S3_BUCKET)/ --recursive --cache-control max-age=$(SHORT_TTL) --content-type text/html

# Gives robots.txt (if it exists) a Content-Type of text/plain. Twitter is
# rabid about this.
.PHONY: deploy-robots
deploy-robots:
	if [ -f $(TARGET_DIR)/robots.txt ]; then \
		$(S3_CP) $(TARGET_DIR)/robots.txt s3://$(S3_BUCKET)/ --cache-control max-age=$(SHORT_TTL) --content-type text/plain; \
	else \
		echo "no robots.txt"; \
	fi

# Applies the cache times above to fonts, images, photographs, and videos that
# are already in S3, which `make deploy` skips. Only needed after changing them.
# Set AWS_CLI_FLAGS=--dryrun to see what it'd do. Afterwards, CloudFront keeps
# the old headers for as long as they said to, unless it's invalidated.
#
# Usage:
#     make assets-recache S3_BUCKET=brandur.org
.PHONY: assets-recache
assets-recache:
ifndef S3_BUCKET
	$(error S3_BUCKET is required)
endif
	FONTS_CACHE='$(FONTS_CACHE)' IMAGES_CACHE='$(IMAGES_CACHE)' PHOTOS_CACHE='$(PHOTOS_CACHE)' \
		scripts/recache_assets.sh $(S3_BUCKET) $(AWS_CLI_FLAGS)

#
# Search
#

# Turbopuffer namespace used by `make dev`. Production's namespace is the
# default in main.go, and is only ever indexed by CI.
SEARCH_DEV_NAMESPACE ?= brandur-org-search-dev

# Region and function name for the search API Lambda. See
# scripts/search_lambda_setup.sh for one-time setup.
SEARCH_LAMBDA_REGION ?= us-east-1
SEARCH_LAMBDA_FUNCTION ?= brandur-org-search
SEARCH_LAMBDA_BUILD_DIR := tmp/search-lambda

# Syncs search documents from the last build to Turbopuffer. Requires
# TURBOPUFFER_API_KEY with write access.
.PHONY: search-index
search-index:
	go run . search-index

# Copies the daily summaries that /stats is built from out of S3 into
# STATS_DIR (default ./tmp/stats), downloading only new ones.
.PHONY: stats-sync
stats-sync:
	scripts/stats_update.sh sync

# The two halves of `make stats-update`, so that CI can summarize logs for a
# build, but only upload the summaries once its checks have passed.
.PHONY: stats-summarize
stats-summarize:
	scripts/stats_update.sh summarize

.PHONY: stats-upload
stats-upload:
	scripts/stats_update.sh upload

# Syncs summaries, then summarizes CloudFront logs for recent days that have
# none and uploads them. Set STATS_DAYS to look further back than a week.
.PHONY: stats-update
stats-update:
	scripts/stats_update.sh update

# Prints traffic over the last few hours, straight from CloudFront logs. Set
# STATS_HOURS to change how many, like `make stats-now STATS_HOURS=12`.
.PHONY: stats-now
stats-now:
	@scripts/stats_now.sh

# Serves the search API locally on port 5003. Run the site with
# SEARCH_API_URL=http://localhost:5003/api to use it.
.PHONY: search-serve
search-serve:
	go run . search-serve

# Builds the search Lambda for the provided.al2023 runtime on ARM.
.PHONY: search-lambda-build
search-lambda-build:
	rm -rf $(SEARCH_LAMBDA_BUILD_DIR)
	mkdir -p $(SEARCH_LAMBDA_BUILD_DIR)
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -tags lambda.norpc -trimpath -ldflags="-s -w" \
		-o $(SEARCH_LAMBDA_BUILD_DIR)/bootstrap ./lambdas/search
	cd $(SEARCH_LAMBDA_BUILD_DIR) && zip -q search-lambda.zip bootstrap

# Builds and deploys new code to the existing search Lambda.
.PHONY: search-lambda-deploy
search-lambda-deploy: check-aws-keys search-lambda-build
	$(MAKE) search-lambda-update

# Deploys what `make search-lambda-build` last built.
.PHONY: search-lambda-update
search-lambda-update: check-aws-keys
	aws lambda update-function-code --region $(SEARCH_LAMBDA_REGION) \
		--function-name $(SEARCH_LAMBDA_FUNCTION) \
		--zip-file fileb://$(SEARCH_LAMBDA_BUILD_DIR)/search-lambda.zip \
		--output text --query 'LastUpdateStatus'
	aws lambda wait function-updated-v2 --region $(SEARCH_LAMBDA_REGION) \
		--function-name $(SEARCH_LAMBDA_FUNCTION)

# Invalidates CloudFront's cache for paths specified in PATHS.

# Usage:
#     make PATHS="/fragments /fragments/six-weeks" invalidate
.PHONY: invalidate
invalidate: check-aws-keys check-cloudfront-id
ifndef PATHS
	$(error PATHS is required)
endif
	aws cloudfront create-invalidation --distribution-id $(CLOUDFRONT_ID) --paths ${PATHS}

# Invalidates CloudFront's entire cache. Paths need a wildcard to match
# anything beneath them (a bare `/` only invalidates the home page).
.PHONY: invalidate-all
invalidate-all: check-aws-keys check-cloudfront-id
	aws cloudfront create-invalidation --distribution-id $(CLOUDFRONT_ID) --paths '/*'

# Invalidates CloudFront's cached assets.
.PHONY: invalidate-assets
invalidate-assets: check-aws-keys check-cloudfront-id
	aws cloudfront create-invalidation --distribution-id $(CLOUDFRONT_ID) --paths '/assets/*'

# Invalidates CloudFront's cached index pages. This is useful, but not
# necessarily required, when publishing articles or new data (if it's not run,
# anything cached in CloudFront will expire naturally after SHORT_TTL).
.PHONY: invalidate-indexes
invalidate-indexes: check-aws-keys check-cloudfront-id
	aws cloudfront create-invalidation --distribution-id $(CLOUDFRONT_ID) --paths / /articles /articles.atom /fragments /fragments.atom /nanoglyphs /nanoglyphs.atom /now /passages /passages.atom /twitter

.PHONY: killall
killall:
	killall sorg

.PHONY: lint
lint:
	golangci-lint run --fix

# Runs the site build loop (rebuilding on changes) along with the local search
# API so that search works on /search and in the Cmd+K modal.
#
# The loop is for local development: it includes drafts (unless DRAFTS=false),
# reloads open pages in the browser after each rebuild, and serves unminified
# CSS.
#
# Search uses its own development namespace (SEARCH_DEV_NAMESPACE), never
# production's. The loop indexes into it after each build that changes search
# documents (SEARCH_INDEX_ON_BUILD), so it needs TURBOPUFFER_API_KEY with write
# access. See docs/search.md.
#
# The search server is stopped when the loop exits. `go run` doesn't forward
# SIGTERM to the program it's running, so kill its child process as well as
# `go run` itself.
#
# In a terminal that supports it (like Rex), the loop restarts with the
# terminal after a crash or reboot. The recipe's shell reports `make dev` for
# its parent, make, and keeps the token that reports need from the programs it
# starts.
.PHONY: dev
dev:
	scripts/report_program_resume.sh "$$PPID" make dev; \
	unset OSC7577_TOKEN; \
	export TURBOPUFFER_NAMESPACE=$(SEARCH_DEV_NAMESPACE); \
	go run . search-serve & SEARCH_PID=$$!; \
	trap 'pkill -P $$SEARCH_PID; kill $$SEARCH_PID 2>/dev/null' EXIT; \
	SEARCH_API_URL=http://localhost:5003/api SEARCH_INDEX_ON_BUILD=true go run . loop

# The bucket that photographs and videos are served from. A list of each
# kind's files is published alongside them. See docs/photographs.md.
ASSETS_PUBLISHED_BUCKET := brandur.org
ASSETS_PUBLISHED_LIST := _published.txt

# Another bucket whose files count as published too. Only for building the
# development site, whose own bucket has photos of drafts that production
# doesn't. Don't set it for `make assets-publish-list`, which would publish a
# list with files that production doesn't have.
ASSETS_PUBLISHED_EXTRA_BUCKET ?=

# Lists the files of each kind of asset that production already has (into
# PHOTOS_PUBLISHED_FILE and VIDEOS_PUBLISHED_FILE) so that a build skips them.
.PHONY: assets-list-published
assets-list-published: photographs-list-published videos-list-published

# Publishes the list of each kind of asset that production has, for builds that
# don't have AWS access (like on a development machine). Run after a deploy so
# that they include the deploy's new files.
.PHONY: assets-publish-list
assets-publish-list: photographs-publish-list videos-publish-list

# Lists the photo files that production already has into PHOTOS_PUBLISHED_FILE,
# one per line relative to the photographs directory. Fails if production has
# none, because a build would then try to remake every photo.
.PHONY: photographs-list-published
photographs-list-published: check-photos-published-file
ifdef AWS_ACCESS_KEY_ID
	scripts/list_published.sh $(ASSETS_PUBLISHED_BUCKET) photographs $(PHOTOS_PUBLISHED_FILE) --require-nonempty $(ASSETS_PUBLISHED_EXTRA_BUCKET)
else
	# No AWS access key. Skipping photographs-list-published.
endif

.PHONY: photographs-publish-list
photographs-publish-list: photographs-list-published
ifdef AWS_ACCESS_KEY_ID
	aws s3 cp $(PHOTOS_PUBLISHED_FILE) s3://$(ASSETS_PUBLISHED_BUCKET)/photographs/$(ASSETS_PUBLISHED_LIST) --acl public-read --cache-control max-age=60 --content-type "text/plain; charset=utf-8"
else
	# No AWS access key. Skipping photographs-publish-list.
endif

# Lists the video files that production already has into VIDEOS_PUBLISHED_FILE,
# one per line relative to the videos directory. Unlike photos, there are few
# enough that having none isn't an error.
.PHONY: videos-list-published
videos-list-published: check-videos-published-file
ifdef AWS_ACCESS_KEY_ID
	scripts/list_published.sh $(ASSETS_PUBLISHED_BUCKET) videos $(VIDEOS_PUBLISHED_FILE) --allow-empty $(ASSETS_PUBLISHED_EXTRA_BUCKET)
else
	# No AWS access key. Skipping videos-list-published.
endif

.PHONY: videos-publish-list
videos-publish-list: videos-list-published
ifdef AWS_ACCESS_KEY_ID
	aws s3 cp $(VIDEOS_PUBLISHED_FILE) s3://$(ASSETS_PUBLISHED_BUCKET)/videos/$(ASSETS_PUBLISHED_LIST) --acl public-read --cache-control max-age=60 --content-type "text/plain; charset=utf-8"
else
	# No AWS access key. Skipping videos-publish-list.
endif

.PHONY: test
test:
	go test ./...

.PHONY: test-nocache
test-nocache:
	go test -count=1 ./...

.PHONY: vet
vet:
	go vet ./...

#
# Helpers
#

# Requires that variables necessary to make an AWS API call are in the
# environment.
.PHONY: check-aws-keys
check-aws-keys:
ifndef AWS_ACCESS_KEY_ID
	$(error AWS_ACCESS_KEY_ID is required)
endif
ifndef AWS_SECRET_ACCESS_KEY
	$(error AWS_SECRET_ACCESS_KEY is required)
endif

# Requires that variables necessary to update a CloudFront distribution are in
# the environment.
.PHONY: check-cloudfront-id
check-cloudfront-id:
ifndef CLOUDFRONT_ID
	$(error CLOUDFRONT_ID is required)
endif

.PHONY: check-target-dir
check-target-dir:
ifndef TARGET_DIR
	$(error TARGET_DIR is required)
endif

.PHONY: check-photos-published-file
check-photos-published-file:
ifndef PHOTOS_PUBLISHED_FILE
	$(error PHOTOS_PUBLISHED_FILE is required)
endif

.PHONY: check-videos-published-file
check-videos-published-file:
ifndef VIDEOS_PUBLISHED_FILE
	$(error VIDEOS_PUBLISHED_FILE is required)
endif
