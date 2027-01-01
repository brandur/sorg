package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAssetsRelease(t *testing.T) {
	var (
		dir   = t.TempDir()
		write = func(path, content string) {
			t.Helper()
			path = filepath.Join(dir, "content", path)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		}
		release = func() string {
			t.Helper()
			release, err := assetsRelease(dir)
			require.NoError(t, err)
			return release
		}
	)

	_, err := assetsRelease(dir)
	require.Error(t, err)

	write("javascripts/a.js", "one")
	write("stylesheets/a.css", "one")
	original := release()
	require.Regexp(t, `^[0-9a-f]{12}$`, original)
	require.Equal(t, original, release())

	// Not CSS or JavaScript.
	write("stylesheets/.DS_Store", "junk")
	require.Equal(t, original, release())

	// Changes of the same size count.
	write("stylesheets/a.css", "two")
	changedCSS := release()
	require.NotEqual(t, original, changedCSS)

	write("javascripts/a.js", "two")
	require.NotEqual(t, changedCSS, release())

	write("javascripts/a.js", "one")
	write("stylesheets/a.css", "one")
	require.Equal(t, original, release())

	write("stylesheets/b.css", "")
	require.NotEqual(t, original, release())
}
