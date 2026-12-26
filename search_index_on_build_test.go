package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/brandur/sorg/internal/search"
)

func TestCheckSearchIndexOnBuild(t *testing.T) {
	require.ErrorContains(t, checkSearchIndexOnBuild(search.DefaultNamespace, "key"), "refusing to index production namespace")
	require.ErrorContains(t, checkSearchIndexOnBuild("brandur-org-search-dev", ""), "TURBOPUFFER_API_KEY")
	require.NoError(t, checkSearchIndexOnBuild("brandur-org-search-dev", "key"))
}
