# Tailwind

Configuration (theme, plugins, and which files are scanned for classes) is in `content/stylesheets/tailwind_base.css`. CI regenerates the CSS with the version pinned as `TAILWIND_VERSION` in `.github/workflows/ci.yaml` and fails if it differs from what's checked in, so use the same version locally.

Install static binary:

    curl -sLO https://github.com/tailwindlabs/tailwindcss/releases/latest/download/tailwindcss-macos-arm64
    chmod +x tailwindcss-macos-arm64
    mv tailwindcss-macos-arm64 /usr/local/bin/tailwindcss

Start watch process:

    tailwindcss -i ./content/stylesheets/tailwind_base.css -o ./content/stylesheets/tailwind.css --watch

Minify for production:

    tailwindcss -i ./content/stylesheets/tailwind_base.css -o ./content/stylesheets/tailwind.min.css --minify
