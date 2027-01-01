package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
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

// Everything that the Dead Letters theme asks for is there.
func TestDeadAssets(t *testing.T) {
	t.Parallel()

	assetRE := regexp.MustCompile(`/assets/((?:fonts|images)/[a-z0-9_/-]+\.(?:avif|webp|woff2))`)
	for _, file := range []string{
		"content/stylesheets/theme_dead.css",
		"layouts/themes/dead.tmpl.html",
		"pages/astrid.tmpl.html",
		"views/themes/dead/index.tmpl.html",
	} {
		data, err := os.ReadFile(file)
		require.NoError(t, err)

		matches := assetRE.FindAllStringSubmatch(string(data), -1)
		require.NotEmpty(t, matches)
		for _, match := range matches {
			require.FileExists(t, "content/"+match[1])
		}
	}
}

// Every page's art, which it names once for both themes, has to have been painted
// for this one too, in both modes and for phones.
func TestDeadArt(t *testing.T) {
	t.Parallel()

	var (
		artRE = regexp.MustCompile(`(?:define|block) "shutter_art" \.?-?}}([a-z-]+){{`)
		names = map[string]struct{}{"splash-1": {}, "splash-2": {}, "splash-3": {}}
	)
	for _, pattern := range []string{"layouts/*.html", "layouts/*/*.html", "pages/*.html", "views/*/*.html", "views/*/*/*.html"} {
		files, err := filepath.Glob(pattern)
		require.NoError(t, err)

		for _, file := range files {
			data, err := os.ReadFile(file)
			require.NoError(t, err)

			for _, match := range artRE.FindAllStringSubmatch(string(data), -1) {
				// The other theme's showcases are never in this one.
				if match[1] != "plain" && !strings.HasSuffix(match[1], "-remaster") {
					names[match[1]] = struct{}{}
				}
			}
		}
	}
	require.Greater(t, len(names), 3)

	// Swapped in _dead_head.tmpl.html.
	require.Contains(t, names, "carrier-pigeon")
	delete(names, "carrier-pigeon")
	names["raven"] = struct{}{}

	for name := range names {
		for _, suffix := range []string{"goth", "goth-small", "cyber", "cyber-small"} {
			require.FileExists(t, "content/images/themes/dead/"+name+"-"+suffix+".webp")
			require.FileExists(t, "content/images/themes/dead/"+name+"-"+suffix+".avif")
		}
	}
}

// Every outfit that Astrid can wear has all of its art, and is on the cover,
// /astrid, and the toggle between them.
func TestDeadOutfits(t *testing.T) {
	t.Parallel()

	head, err := os.ReadFile("views/_dead_head.tmpl.html")
	require.NoError(t, err)

	lists := regexp.MustCompile(`outfits = { goth: \[(.+)\], cyber: \[(.+)\] }`).FindStringSubmatch(string(head))
	require.Len(t, lists, 3)

	secrets := map[string]string{
		"academia":  "views/_dead_logbook.tmpl.html",
		"android":   "views/_dead_print.tmpl.html",
		"atomic":    "views/_dead_atom.tmpl.html",
		"attendant": "views/_dead_window.tmpl.html",
		"hiker":     "views/_dead_lantern.tmpl.html",
		"herald":    "views/_dead_quill.tmpl.html",
		"keeper":    "views/_dead_drawer.tmpl.html",
		"operator":  "views/_dead_switchboard.tmpl.html",
		"waitress":  "views/_dead_martini.tmpl.html",
	}

	// The last ten are only for those who have found them, so they're not in the list.
	for outfit := range strings.SplitSeq(lists[1]+", "+lists[2]+", 'hiker', 'academia', 'attendant', 'operator', 'atomic', 'keeper', 'waitress', 'herald', 'android', 'aurelia'", ", ") {
		outfit = strings.Trim(outfit, "'")

		for _, version := range []string{"", "-eyes", "-face", "-fine", "-fog", "-fog-wide", "-full"} {
			for _, size := range []string{"", "-small"} {
				require.FileExists(t, "content/images/themes/dead/"+outfit+version+size+".webp")
				require.FileExists(t, "content/images/themes/dead/"+outfit+version+size+".avif")
			}
		}

		require.FileExists(t, "content/images/themes/dead/"+outfit+"-frame.webp")
		require.FileExists(t, "content/images/themes/dead/"+outfit+"-frame.avif")

		for file, text := range map[string]string{
			"content/stylesheets/theme_dead.css": `[data-outfit="` + outfit + `"]`,
			"pages/astrid.tmpl.html":             `data-outfit="` + outfit + `"`,
			"views/_dead_booth.tmpl.html":        outfit + "-frame.webp",
			"views/_dead_end.tmpl.html":          `data-outfit="` + outfit + `"`,
			"views/_dead_eyes.tmpl.html":         `data-outfit="` + outfit + `"`,
			"views/_dead_outfits.tmpl.html":      `value="` + outfit + `"`,
			"views/themes/dead/index.tmpl.html":  `data-outfit="` + outfit + `"`,
		} {
			data, err := os.ReadFile(file)
			require.NoError(t, err)
			require.Contains(t, string(data), text, file)
		}
	}

	for outfit, file := range secrets {
		charm, err := os.ReadFile(file)
		require.NoError(t, err)
		require.Contains(t, string(charm), `value="`+outfit+`"`)
		require.Contains(t, string(head), outfit+": 'dead_")
	}

	// This one has a code instead of a charm.
	code, err := os.ReadFile("views/_dead_code_js.tmpl.html")
	require.NoError(t, err)
	require.Contains(t, string(code), "deadToggleSecret('aurelia')")
	require.Contains(t, string(head), "aurelia: 'dead_")
}

// A Japanese character that isn't in Yohaku's font would be in a different one.
func TestYohakuFontCharacters(t *testing.T) {
	t.Parallel()

	script, err := os.ReadFile("scripts/theme_yohaku_font.py")
	require.NoError(t, err)
	match := regexp.MustCompile(`(?m)^JAPANESE = "(.+)"$`).FindSubmatch(script)
	require.NotNil(t, match)
	inFont := string(match[1])

	var (
		characterRE = regexp.MustCompile(`[\p{Han}\p{Hiragana}\p{Katakana}]`)
		numFound    int
		usesRE      = regexp.MustCompile(`_yohaku_kanji\.tmpl\.html" "([^"]+)"|MapVal "Kanji" "([^"]+)"`)
	)
	for _, pattern := range []string{"pages/*.html", "views/*/*.html"} {
		files, err := filepath.Glob(pattern)
		require.NoError(t, err)

		for _, file := range files {
			data, err := os.ReadFile(file)
			require.NoError(t, err)

			for _, use := range usesRE.FindAllStringSubmatch(string(data), -1) {
				numFound++
				for _, character := range characterRE.FindAllString(use[1]+use[2], -1) {
					require.Contains(t, inFont, character, "In %s, but not the font", file)
				}
			}
		}
	}
	require.NotZero(t, numFound)
}
