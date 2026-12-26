package fileutil

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnsureSymlink(t *testing.T) {
	var (
		dir    = t.TempDir()
		source = filepath.Join(dir, "source")
		other  = filepath.Join(dir, "other")
		target = filepath.Join(dir, "target")
	)

	require.NoError(t, os.Mkdir(source, 0o755))
	require.NoError(t, os.Mkdir(other, 0o755))

	requireLink := func(t *testing.T, want string) {
		t.Helper()
		actual, err := os.Readlink(target)
		require.NoError(t, err)
		require.Equal(t, want, actual)
	}

	// Created when missing.
	require.NoError(t, EnsureSymlink(source, target))
	requireLink(t, source)

	// Left alone when right.
	require.NoError(t, EnsureSymlink(source, target))
	requireLink(t, source)

	// Replaced when pointing somewhere else.
	require.NoError(t, EnsureSymlink(other, target))
	requireLink(t, other)

	// Replaced when its source no longer exists.
	require.NoError(t, os.Remove(other))
	require.NoError(t, EnsureSymlink(source, target))
	requireLink(t, source)
}

func TestReadDir(t *testing.T) {
	dir := t.TempDir()
	for _, file := range []string{"a.md", ".hidden", "b.md~", "_meta.toml", "sub/c.md", "sub/deeper/d.md"} {
		path := filepath.Join(dir, file)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, nil, 0o600))
	}

	files, err := ReadDir(dir, nil)
	require.NoError(t, err)
	require.Equal(t, []string{dir + "/a.md"}, files)

	files, err = ReadDir(dir, &ReadDirOptions{ShowMeta: true})
	require.NoError(t, err)
	require.Equal(t, []string{dir + "/_meta.toml", dir + "/a.md"}, files)

	files, err = ReadDir(dir, &ReadDirOptions{RecurseDirs: true})
	require.NoError(t, err)
	require.Equal(t, []string{dir + "/a.md", dir + "/sub/c.md", dir + "/sub/deeper/d.md"}, files)

	_, err = ReadDir(filepath.Join(dir, "missing"), nil)
	require.Error(t, err)
}
