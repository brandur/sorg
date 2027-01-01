package main

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadRoutes(t *testing.T) {
	t.Parallel()

	load := func(data string) ([]*readingRoute, error) {
		t.Helper()
		file := t.TempDir() + "/routes.toml"
		require.NoError(t, os.WriteFile(file, []byte(data), 0o600))
		return loadRoutes(file)
	}

	stop := func(path string) string {
		return "[[routes.stops]]\npath = \"" + path + "\"\ntitle = \"T\"\nyear = 2020\n"
	}

	routes, err := load("[[routes]]\nname = \"A\"\n" + stop("/a") + stop("/both") + stop("/c") +
		"[[routes]]\nname = \"B\"\n" + stop("/both") + stop("/d"))
	require.NoError(t, err)
	require.Empty(t, routes[0].Stops[0].Connections)
	require.Equal(t, []string{"B"}, routes[0].Stops[1].Connections)
	require.Equal(t, []string{"A"}, routes[1].Stops[0].Connections)

	views := routesThrough(routes, "/both")
	require.Len(t, views, 2)
	require.Equal(t, "/a", views[0].Previous.Path)
	require.Equal(t, "/c", views[0].Next.Path)
	require.Nil(t, views[1].Previous)
	require.Equal(t, "/d", views[1].Next.Path)
	require.Empty(t, routesThrough(routes, "/elsewhere"))

	_, err = load("[[routes]]\nname = \"A\"\n" + stop("/a"))
	require.ErrorContains(t, err, "at least two stops")
	_, err = load("[[routes]]\nname = \"A\"\n" + stop("/a") + stop("/a"))
	require.ErrorContains(t, err, "twice")
}

// Every stop on the site's own routes is something that's been published.
func TestRoutesExist(t *testing.T) {
	t.Parallel()

	routes, err := loadRoutes(routesFile)
	require.NoError(t, err)
	require.NotEmpty(t, routes)

	for _, route := range routes {
		for _, stop := range route.Stops {
			file := "content/articles" + stop.Path + ".md"
			if strings.HasPrefix(stop.Path, "/fragments/") {
				file = "content" + stop.Path + ".md"
			}
			require.FileExists(t, file)
		}
	}
}
