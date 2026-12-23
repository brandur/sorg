package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDecodeEnv(t *testing.T) {
	type config struct {
		Enabled  bool   `env:"SORG_TEST_ENABLED,default=true"`
		Name     string `env:"SORG_TEST_NAME"`
		Port     int    `env:"SORG_TEST_PORT,default=5002"`
		Untagged string
	}

	t.Run("Defaults", func(t *testing.T) {
		var c config
		require.NoError(t, decodeEnv(&c))
		require.Equal(t, config{Enabled: true, Port: 5002}, c)
	})

	t.Run("Set", func(t *testing.T) {
		t.Setenv("SORG_TEST_ENABLED", "false")
		t.Setenv("SORG_TEST_NAME", "sorg")
		t.Setenv("SORG_TEST_PORT", "80")

		var c config
		require.NoError(t, decodeEnv(&c))
		require.Equal(t, config{Enabled: false, Name: "sorg", Port: 80}, c)
	})

	t.Run("EmptyUsesDefault", func(t *testing.T) {
		t.Setenv("SORG_TEST_PORT", "")

		var c config
		require.NoError(t, decodeEnv(&c))
		require.Equal(t, 5002, c.Port)
	})

	t.Run("Invalid", func(t *testing.T) {
		t.Setenv("SORG_TEST_PORT", "eighty")

		var c config
		require.EqualError(t, decodeEnv(&c), `invalid integer for SORG_TEST_PORT: "eighty"`)
	})
}
