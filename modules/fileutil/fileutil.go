// Package fileutil provides helpers for working with files, like listing a
// directory's sources and parsing TOML.
package fileutil

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// EnsureDir makes sure that a directory exists, creating it and any parents if
// necessary.
func EnsureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("error creating directory: %w", err)
	}
	return nil
}

// EnsureSymlink makes sure that target is a symbolic link to source,
// replacing whatever's at target if it isn't.
func EnsureSymlink(source, target string) error {
	// A symlink to a source that doesn't exist also produces a "doesn't exist"
	// error, so it's replaced like a missing link.
	_, err := os.Stat(target)
	switch {
	case os.IsNotExist(err):
	case err != nil:
		return fmt.Errorf("error checking symlink: %w", err)
	default:
		actual, err := os.Readlink(target)
		if err != nil {
			return fmt.Errorf("error reading symlink: %w", err)
		}
		if actual == source {
			return nil
		}
	}

	if err := os.RemoveAll(target); err != nil {
		return fmt.Errorf("error removing symlink: %w", err)
	}

	source, err = filepath.Abs(source)
	if err != nil {
		return fmt.Errorf("error getting absolute path for '%s': %w", source, err)
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return fmt.Errorf("error getting absolute path for '%s': %w", target, err)
	}

	if err := os.Symlink(source, target); err != nil {
		return fmt.Errorf("error creating symlink: %w", err)
	}
	return nil
}

// Exists returns whether a file exists. It panics on an error other than the
// file not existing.
func Exists(file string) bool {
	_, err := os.Stat(file)
	if err == nil {
		return true
	}
	if os.IsNotExist(err) {
		return false
	}
	panic(err)
}

// MustAbs is filepath.Abs, but panics instead of returning an error.
func MustAbs(path string) string {
	absPath, err := filepath.Abs(path)
	if err != nil {
		panic(err)
	}
	return absPath
}

// ReadDirOptions are options for ReadDir.
type ReadDirOptions struct {
	// RecurseDirs includes files in subdirectories.
	RecurseDirs bool

	// ShowMeta includes "meta" files, which are prefixed with an underscore,
	// like `_meta.toml`.
	ShowMeta bool
}

// ReadDir returns the paths of the files in a directory, which include the
// directory. Unlike os.ReadDir, it skips directories, hidden files, Vim backups
// (suffixed with a tilde), and unless opts says otherwise, meta files. opts may
// be nil.
func ReadDir(source string, opts *ReadDirOptions) ([]string, error) {
	if opts == nil {
		opts = &ReadDirOptions{}
	}

	entries, err := os.ReadDir(source)
	if err != nil {
		return nil, fmt.Errorf("error reading directory: %w", err)
	}

	files := make([]string, 0, len(entries))
	var dirs []string
	for _, entry := range entries {
		name := entry.Name()
		switch {
		case entry.IsDir():
			dirs = append(dirs, path.Join(source, name))
		case strings.HasPrefix(name, "."), strings.HasSuffix(name, "~"):
		case strings.HasPrefix(name, "_") && !opts.ShowMeta:
		default:
			files = append(files, path.Join(source, name))
		}
	}

	if opts.RecurseDirs {
		for _, dir := range dirs {
			dirFiles, err := ReadDir(dir, opts)
			if err != nil {
				return nil, err
			}
			files = append(files, dirFiles...)
		}
	}

	return files, nil
}

// ReadDirCached is ReadDir, but caches results for a few minutes, because
// listing directories is one of the slower parts of a build loop. The downside
// is that a new file may not be noticed until the cache expires.
//
// Results are cached by directory only, so each directory must always be read
// with the same options.
func ReadDirCached(source string, opts *ReadDirOptions) ([]string, error) {
	readDirCacheMu.Lock()
	entry, ok := readDirCache[source]
	readDirCacheMu.Unlock()
	if ok && time.Now().Before(entry.expires) {
		return entry.files, nil
	}

	files, err := ReadDir(source, opts)
	if err != nil {
		return nil, err
	}

	readDirCacheMu.Lock()
	readDirCache[source] = readDirCacheEntry{files: files, expires: time.Now().Add(readDirCacheTTL)}
	readDirCacheMu.Unlock()
	return files, nil
}

// readDirCacheTTL is how long ReadDirCached keeps a result.
const readDirCacheTTL = 5 * time.Minute

type readDirCacheEntry struct {
	expires time.Time
	files   []string
}

// readDirCache holds ReadDirCached results by directory. A build only reads
// a fixed set of directories, so expired entries are replaced on their next
// read rather than cleaned up.
var (
	readDirCache   = make(map[string]readDirCacheEntry)
	readDirCacheMu sync.Mutex
)
