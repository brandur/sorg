package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/common"
	"github.com/brandur/sorg/internal/newsletter"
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
	require.Len(t, art, 12)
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

// Everything that Soundings asks for is there, including the smaller art that phones get.
func TestSoundingsAssets(t *testing.T) {
	t.Parallel()

	css, err := os.ReadFile("content/stylesheets/theme_soundings.css")
	require.NoError(t, err)
	layout, err := os.ReadFile("layouts/themes/soundings.tmpl.html")
	require.NoError(t, err)
	var view []byte
	files, err := filepath.Glob("views/_soundings_*.tmpl.html")
	require.NoError(t, err)
	for _, file := range append(files, "pages/search.tmpl.html", "views/themes/soundings/index.tmpl.html") {
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		view = append(view, data...)
	}

	assets := regexp.MustCompile(`/assets/((?:fonts|images)/[a-z0-9_/-]+\.(?:avif|webp|woff2))`).
		FindAllStringSubmatch(string(css)+string(layout), -1)
	require.NotEmpty(t, assets)
	for _, match := range assets {
		require.FileExists(t, "content/"+match[1])
	}

	art := regexp.MustCompile(`"views/_soundings_art.tmpl.html" \(Map \(MapVal "Name" "([a-z0-9-]+)"\) \(MapVal "Small" (true|false)\)`).
		FindAllStringSubmatch(string(view), -1)
	require.NotEmpty(t, art)
	require.Len(t, art, strings.Count(string(view), `template "views/_soundings_art.tmpl.html"`))
	for _, match := range art {
		for _, extension := range []string{".avif", ".webp"} {
			require.FileExists(t, "content/images/themes/soundings/"+match[1]+extension)
			if match[2] == "true" {
				require.FileExists(t, "content/images/themes/soundings/"+match[1]+"-small"+extension)
			}
		}
	}

	// The script draws the water down to where the stylesheet says it is.
	script, err := os.ReadFile("content/javascripts/soundings.js")
	require.NoError(t, err)
	bands := regexp.MustCompile(`--soundings-band: (\d+)px;`).FindAllStringSubmatch(string(css), -1)
	require.Len(t, bands, 2)
	require.Contains(t, string(script), "BAND = "+bands[0][1]+", BAND_PHONE = "+bands[1][1]+";")
}

// Every page that has the themes is in Soundings too, as one of the kinds of page
// that its stylesheet knows about.
func TestSoundingsPages(t *testing.T) {
	t.Parallel()

	var (
		kind   = regexp.MustCompile(`{{- define "soundings_page" -}}(.+){{- end -}}`)
		kinds  = regexp.MustCompile(`^(article|deck|survey|{{if \.IsIndex}}deck{{else}}article{{end}})$`)
		themed = regexp.MustCompile(`template "(layouts/(atoms|nanoglyphs|passages|sequences)|views/_themes_head)\.tmpl\.html"`)
		num    int
	)
	for _, pattern := range []string{"pages/*.tmpl.html", "views/*/*.tmpl.html"} {
		files, err := filepath.Glob(pattern)
		require.NoError(t, err)
		for _, file := range files {
			data, err := os.ReadFile(file)
			require.NoError(t, err)
			if !themed.Match(data) {
				continue
			}
			num++
			match := kind.FindSubmatch(data)
			require.NotNil(t, match, "%s has to define soundings_page", file)
			require.Regexp(t, kinds, string(match[1]), file)
		}
	}
	require.NotZero(t, num)
}

// The crew's hats are for animals that exist.
func TestSoundingsHats(t *testing.T) {
	t.Parallel()

	js, err := os.ReadFile("content/javascripts/soundings.js")
	require.NoError(t, err)

	_, hats, found := strings.Cut(string(js), "var HATS = {")
	require.True(t, found)
	hats, _, found = strings.Cut(hats, "};")
	require.True(t, found)

	names := regexp.MustCompile(`'([a-z0-9-]+)': \[\[`).FindAllStringSubmatch(hats, -1)
	require.NotEmpty(t, names)
	for _, name := range names {
		require.FileExists(t, "content/images/themes/soundings/"+name[1]+".webp")
	}
	require.FileExists(t, "content/images/themes/soundings/beanie.webp")
}

// Newsletter emails have none of it.
func TestSoundingsEmail(t *testing.T) {
	t.Parallel()

	c := builder.NewContext(&builder.Args{Log: getLog(), SourceDir: ".", TargetDir: t.TempDir()})
	for _, view := range []string{"nanoglyphs", "passages"} {
		var b bytes.Buffer
		err := NewDependencyRegistry().renderGoTemplateWriter(t.Context(), c, "views/"+view+"/show.tmpl.html", &b, map[string]any{
			"InEmail":   true,
			"Issue":     &newsletter.Issue{Title: "An issue"},
			"Title":     "An issue",
			"URLPrefix": "https://example.com",
		})
		require.NoError(t, err)
		require.Contains(t, b.String(), "An issue")
		require.NotContains(t, b.String(), "soundings")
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

			// It has art of its own here.
			if strings.Contains(string(data), `define "dead_page_art"`) {
				continue
			}

			for _, match := range artRE.FindAllStringSubmatch(string(data), -1) {
				// The other theme's showcases are never in this one.
				if match[1] != "plain" && !strings.HasSuffix(match[1], "-remaster") {
					names[match[1]] = struct{}{}
				}
			}
		}
	}
	require.Greater(t, len(names), 3)

	// Each of the other theme's objects is swapped for one of this one's.
	head, err := os.ReadFile("views/_dead_head.tmpl.html")
	require.NoError(t, err)
	_, objects, found := strings.Cut(string(head), "var deadObjects = {")
	require.True(t, found)
	objects, _, found = strings.Cut(objects, "}")
	require.True(t, found)
	swaps := regexp.MustCompile(`'([a-z-]+)': '([a-z-]+)'`).FindAllStringSubmatch(objects, -1)
	require.NotEmpty(t, swaps)
	for _, swap := range swaps {
		require.Contains(t, names, swap[1])
		delete(names, swap[1])
		names[swap[2]] = struct{}{}
	}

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
		"android":      "views/_dead_print.tmpl.html",
		"atomic":       "views/_dead_atom.tmpl.html",
		"attendant":    "views/_dead_window.tmpl.html",
		"editor":       "views/_dead_logbook.tmpl.html",
		"hiker":        "views/_dead_lantern.tmpl.html",
		"herald":       "views/_dead_quill.tmpl.html",
		"keeper":       "views/_dead_drawer.tmpl.html",
		"operator":     "views/_dead_switchboard.tmpl.html",
		"photographer": "views/_dead_camera.tmpl.html",
		"waitress":     "views/_dead_martini.tmpl.html",
	}

	// The last twelve are only for those who have found them, so they're not in the list.
	for outfit := range strings.SplitSeq(lists[1]+", "+lists[2]+", 'hiker', 'editor', 'attendant', 'operator', 'atomic', 'keeper', 'waitress', 'herald', 'android', 'photographer', 'aurelia', 'light'", ", ") {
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

	// And this one is from overloading the lights, or a search.
	light, err := os.ReadFile("views/_dead_light_js.tmpl.html")
	require.NoError(t, err)
	require.Contains(t, string(light), "deadWearSecret('light')")
	require.Contains(t, string(head), "light: 'dead_")
}
