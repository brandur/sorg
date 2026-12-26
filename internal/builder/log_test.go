package builder

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestColorizer(t *testing.T) {
	color := &colorizer{LogColor: true}
	require.Equal(t, "\x1b[1m\x1b[31mJob error:\x1b[0m\x1b[0m", color.Bold(color.Red("Job error:")))

	plain := &colorizer{LogColor: false}
	require.Equal(t, "Job error:", plain.Bold(plain.Red("Job error:")))
}
