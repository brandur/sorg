package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/brandur/sorg/internal/common"
)

func TestCheckThemeCharacter(t *testing.T) {
	for _, character := range themeCharacters {
		require.NoError(t, checkThemeCharacter(character))

		for _, mode := range []string{"dark", "light"} {
			for _, name := range []string{"", "-dots"} {
				for _, size := range []string{"", "-small"} {
					require.FileExists(t, "content/images/themes/shutter/"+character+name+"-"+mode+size+".webp")
				}
			}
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

	requireView(common.ViewsDir+"/themes/shutter/index.tmpl.html", "shutter", home)
	requireView(common.ViewsDir+"/themes/shutter/index.tmpl.html", "shutter", "views/index.tmpl.html")

	// Themes are off.
	requireView(home, "", home)
	requireView(home, themeNone, home)

	// A theme's own view, which is what /shutter renders, is never replaced.
	requireView(common.ViewsDir+"/themes/shutter/index.tmpl.html", "shutter", common.ViewsDir+"/themes/shutter/index.tmpl.html")
	requireView(common.ViewsDir+"/themes/shutter/index.tmpl.html", themeNone, common.ViewsDir+"/themes/shutter/index.tmpl.html")

	// The theme has no version of the view, or it's not a view.
	requireView(common.ViewsDir+"/feather.tmpl.html", "shutter", common.ViewsDir+"/feather.tmpl.html")
	requireView("pages/about.tmpl.html", "shutter", "pages/about.tmpl.html")

	_, err := themedView("shuttr", home)
	require.ErrorContains(t, err, `error finding theme "shuttr"`)
}

// Every page's art needs all its files, and rules in the CSS that pick the same
// ones as the script that preloads them (views/_shutter_head.tmpl.html).
func TestShutterArt(t *testing.T) {
	t.Parallel()

	var templates []string
	for _, pattern := range []string{"layouts/*.html", "pages/*.html", "views/*/*.html"} {
		matches, err := filepath.Glob(pattern)
		require.NoError(t, err)
		templates = append(templates, matches...)
	}

	var (
		art   = map[string]struct{}{}
		artRE = regexp.MustCompile(`(?:define|block) "shutter_art" (?:\. ?)?-?}}([a-z-]+){{`)
	)
	for _, template := range templates {
		data, err := os.ReadFile(template)
		require.NoError(t, err)
		for _, match := range artRE.FindAllStringSubmatch(string(data), -1) {
			art[match[1]] = struct{}{}
		}
	}
	require.Len(t, art, 11)
	for _, character := range themeCharacters {
		art[character] = struct{}{}
	}
	art["lady-poster"] = struct{}{} // from the toggle on /lady

	css, err := os.ReadFile("content/stylesheets/theme_shutter.css")
	require.NoError(t, err)

	for name := range art {
		layers := []string{"", "-dots"}
		if name == "plain" { // nothing in front of the dots
			layers = []string{"-dots"}
		}
		for _, layer := range layers {
			for _, mode := range []string{"-light", "-dark"} {
				for _, size := range []string{"", "-small"} {
					file := "images/themes/shutter/" + name + layer + mode + size + ".webp"
					require.FileExists(t, "content/"+file)
					require.Contains(t, string(css), "url('/assets/"+file+"')")
				}
			}
		}
	}

	// Also from that toggle, and the same in light and dark mode.
	for _, size := range []string{"", "-small"} {
		file := "images/themes/shutter/lady-full" + size + ".webp"
		require.FileExists(t, "content/"+file)
		require.Contains(t, string(css), "url('/assets/"+file+"')")
	}
}
