package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/brandur/sorg/internal/common"
)

func TestCheckThemeCharacter(t *testing.T) {
	for _, character := range themeCharacters {
		require.NoError(t, checkThemeCharacter(character))

		for _, mode := range []string{"dark", "light"} {
			require.FileExists(t, "content/images/themes/vintage_ad/"+character+"-"+mode+".webp")
		}
	}

	require.ErrorContains(t, checkThemeCharacter("gentelman"), `unknown theme character "gentelman"`)
}

func TestThemedView(t *testing.T) {
	const home = common.ViewsDir + "/index.tmpl.html"

	requireView := func(expected, theme, source string) {
		t.Helper()
		view, err := themedView(theme, source)
		require.NoError(t, err)
		require.Equal(t, expected, view)
	}

	requireView(common.ViewsDir+"/themes/vintage_ad/index.tmpl.html", "vintage_ad", home)
	requireView(common.ViewsDir+"/themes/vintage_ad/index.tmpl.html", "vintage_ad", "views/index.tmpl.html")

	// Themes are off.
	requireView(home, "", home)
	requireView(home, themeNone, home)

	// A theme's own view, which is what /shutter renders, is never replaced.
	requireView(common.ViewsDir+"/themes/vintage_ad/index.tmpl.html", "vintage_ad", common.ViewsDir+"/themes/vintage_ad/index.tmpl.html")
	requireView(common.ViewsDir+"/themes/vintage_ad/index.tmpl.html", themeNone, common.ViewsDir+"/themes/vintage_ad/index.tmpl.html")

	// The theme has no version of the view, or it's not a view.
	requireView(common.ViewsDir+"/feather.tmpl.html", "vintage_ad", common.ViewsDir+"/feather.tmpl.html")
	requireView("pages/about.tmpl.html", "vintage_ad", "pages/about.tmpl.html")

	_, err := themedView("vintage_add", home)
	require.ErrorContains(t, err, `error finding theme "vintage_add"`)
}
