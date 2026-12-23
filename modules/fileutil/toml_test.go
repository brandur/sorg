package fileutil

import (
	"os"
	"path/filepath"
	"testing"

	assert "github.com/stretchr/testify/require"
)

// writeTempFile writes data to a file in a temporary directory, and returns
// its path.
func writeTempFile(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file")
	assert.NoError(t, os.WriteFile(path, data, 0o600))
	return path
}

func TestSplitFrontmatter(t *testing.T) {
	type testStruct struct {
		Foo string `toml:"foo"`
	}

	{
		path := writeTempFile(t, []byte(`+++
foo = "bar"
+++

other`))

		var v testStruct
		content, err := ParseTOMLFrontmatter(path, &v)
		assert.NoError(t, err)
		assert.Equal(t, "bar", v.Foo)
		assert.Equal(t, []byte("other"), content)
	}

	{
		path := writeTempFile(t, []byte("other"))

		var v testStruct
		content, err := ParseTOMLFrontmatter(path, &v)
		assert.NoError(t, err)
		assert.Empty(t, v.Foo)
		assert.Equal(t, []byte("other"), content)
	}

	{
		path := writeTempFile(t, []byte(`+++
foo = "bar"
+++
`))

		var v testStruct
		content, err := ParseTOMLFrontmatter(path, &v)
		assert.NoError(t, err)
		assert.Equal(t, "bar", v.Foo)
		assert.Equal(t, []byte(nil), content)
	}

	{
		path := writeTempFile(t, []byte(`foo = "bar"
foo = "bar"
+++
`))

		var v testStruct
		content, err := ParseTOMLFrontmatter(path, &v)
		assert.Equal(t, errBadFrontmatter, err)
		assert.Equal(t, []byte(nil), content)
	}
}
