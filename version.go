package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Release is the version in the URLs of CSS and JavaScript, like
// `/assets/<Release>/stylesheets/tailwind.min.css`. `sorg build` sets it to a
// hash of them, so their URLs change exactly when they do, and browsers can
// cache them for a year (see "Caching" in `docs/deployment.md`). The
// development loop leaves it at its default, and has browsers check for changes
// instead.
var Release = "dev"

// assetsRelease returns a hash of the names and contents of the files in
// `content/stylesheets` and `content/javascripts`.
func assetsRelease(sourceDir string) (string, error) {
	hash := sha256.New()

	for _, dir := range []string{"javascripts", "stylesheets"} {
		// Goes through files in lexical order, so the hash is stable.
		root := filepath.Join(sourceDir, "content", dir)
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if ext := filepath.Ext(path); entry.IsDir() || ext != ".css" && ext != ".js" {
				return nil
			}

			data, err := os.ReadFile(path) //nolint:gosec // the site's own source
			if err != nil {
				return fmt.Errorf("error reading file: %w", err)
			}
			name, err := filepath.Rel(root, path)
			if err != nil {
				return fmt.Errorf("error getting relative path: %w", err)
			}

			// Lengths keep a file's name and contents from running together.
			fmt.Fprintf(hash, "%s/%s %d\n", dir, filepath.ToSlash(name), len(data))
			hash.Write(data)
			return nil
		})
		if err != nil {
			return "", fmt.Errorf("error hashing %q: %w", root, err)
		}
	}

	return hex.EncodeToString(hash.Sum(nil))[:12], nil
}
