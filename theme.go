package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/brandur/sorg/internal/common"
)

// themeNone is a value for Conf.Theme that turns themes off.
const themeNone = "none"

// themeCharacters are the values for Conf.ThemeCharacter. Each has art in
// content/images/themes/vintage_ad and a rule in theme_vintage_ad.css.
var themeCharacters = []string{"gentleman", "lady"}

// checkThemeCharacter returns an error for a character that doesn't exist,
// which would otherwise look the same as the default one.
func checkThemeCharacter(character string) error {
	if !slices.Contains(themeCharacters, character) {
		return fmt.Errorf("unknown theme character %q (should be one of: %s)",
			character, strings.Join(themeCharacters, ", "))
	}
	return nil
}

// themedView returns the view to render in place of source under a theme.
//
// A theme is a directory in views/themes that mirrors views, and replaces any
// view that it has a file for: views/themes/vintage_ad/index.tmpl.html is
// rendered instead of views/index.tmpl.html, with the same locals. Everything
// else comes back unchanged, so a theme can cover as little as one page. See
// docs/themes.md.
//
// Only the view that a page starts from is replaced, not the layouts and
// partials that it includes.
func themedView(theme, source string) (string, error) {
	if theme == "" || theme == themeNone {
		return source, nil
	}

	view, ok := strings.CutPrefix(path.Clean(source), path.Clean(common.ViewsDir)+"/")
	if !ok {
		return source, nil
	}

	// A misspelled theme would otherwise look the same as no theme at all.
	themeDir := common.ViewsDir + "/themes/" + theme
	if _, err := os.Stat(themeDir); err != nil {
		return "", fmt.Errorf("error finding theme %q: %w", theme, err)
	}

	themed := themeDir + "/" + view
	if _, err := os.Stat(themed); errors.Is(err, fs.ErrNotExist) {
		return source, nil
	} else if err != nil {
		return "", fmt.Errorf("error finding themed view: %w", err)
	}

	return themed, nil
}
