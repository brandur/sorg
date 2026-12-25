package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// firstPartyDomain is the domain that pages may load things from, along with
// its subdomains.
const firstPartyDomain = "brandur.org"

// checkThirdParty checks that nothing in a built site is loaded from another
// domain, like a script, stylesheet, font, image, video, or embed, returning
// an error that names everything that is. Links to other sites are fine.
//
// It looks at HTML, CSS, and the most common ways for JavaScript to load
// something from a literal URL. It can't see a URL that a script puts
// together as it runs.
func checkThirdParty(targetDir string) error {
	var errs []error
	check := func(path string, find func(data []byte) []string) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("error reading file: %w", err)
		}
		name, err := filepath.Rel(targetDir, path)
		if err != nil {
			return fmt.Errorf("error getting relative path: %w", err)
		}
		urls := find(data)
		slices.Sort(urls)
		for _, u := range slices.Compact(urls) {
			errs = append(errs, fmt.Errorf("%s loads %s", name, u))
		}
		return nil
	}

	// Pages have no file extension, so they're recognized by their content.
	// Images and other assets are symlinked, which WalkDir doesn't follow.
	err := filepath.WalkDir(targetDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		return check(path, func(data []byte) []string {
			if !isHTMLPage(data) {
				return nil
			}
			return thirdPartyInHTML(data)
		})
	})
	if err != nil {
		return fmt.Errorf("error walking %q: %w", targetDir, err)
	}

	for pattern, find := range map[string]func(string) []string{
		"javascripts/*.js":  thirdPartyInJS,
		"stylesheets/*.css": thirdPartyInCSS,
	} {
		paths, err := filepath.Glob(filepath.Join(targetDir, "assets", Release, pattern))
		if err != nil {
			return fmt.Errorf("error listing assets: %w", err)
		}
		for _, path := range paths {
			if err := check(path, func(data []byte) []string { return find(string(data)) }); err != nil {
				return err
			}
		}
	}

	return errors.Join(errs...)
}

func isHTMLPage(data []byte) bool {
	start := bytes.ToLower(bytes.TrimSpace(data[:min(len(data), 512)]))
	return bytes.HasPrefix(start, []byte("<!doctype html")) || bytes.HasPrefix(start, []byte("<html"))
}

// loadingAttrs are the attributes that make a browser load something, by
// element. A `link` only does for some values of `rel`.
var loadingAttrs = map[string][]string{
	"audio":   {"src"},
	"base":    {"href"}, // makes every relative URL third party
	"embed":   {"src"},
	"feimage": {"href", "xlink:href"},
	"iframe":  {"src"},
	"image":   {"href", "xlink:href"},
	"img":     {"src", "srcset"},
	"input":   {"src"},
	"link":    {"href", "imagesrcset"},
	"object":  {"data"},
	"script":  {"href", "src", "xlink:href"},
	"source":  {"src", "srcset"},
	"track":   {"src"},
	"use":     {"href", "xlink:href"},
	"video":   {"poster", "src"},
}

var loadingRels = []string{
	"apple-touch-icon", "apple-touch-icon-precomposed", "dns-prefetch", "icon", "manifest", "mask-icon",
	"modulepreload", "preconnect", "prefetch", "preload", "stylesheet",
}

// thirdPartyInHTML returns the URLs that a page loads from other domains.
func thirdPartyInHTML(data []byte) []string {
	var (
		found     []string
		inside    string // the element that text is directly inside of
		tokenizer = html.NewTokenizer(bytes.NewReader(data))
	)
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			if err := tokenizer.Err(); !errors.Is(err, io.EOF) {
				found = append(found, fmt.Sprintf("something unknown (error parsing: %v)", err))
			}
			return found

		case html.EndTagToken:
			inside = ""

		case html.TextToken:
			switch inside {
			case "noscript":
				found = append(found, thirdPartyInHTML(tokenizer.Raw())...)
			case "script":
				found = append(found, thirdPartyInJS(string(tokenizer.Raw()))...)
			case "style":
				found = append(found, thirdPartyInCSS(string(tokenizer.Raw()))...)
			}

		case html.SelfClosingTagToken, html.StartTagToken:
			token := tokenizer.Token()
			inside = token.Data
			found = append(found, thirdPartyInTag(token)...)

		case html.CommentToken, html.DoctypeToken:
		}
	}
}

func thirdPartyInTag(token html.Token) []string {
	attrs := make(map[string]string, len(token.Attr))
	for _, attr := range token.Attr {
		attrs[attr.Key] = attr.Val
	}

	found := thirdPartyInCSS(attrs["style"])

	if token.Data == "link" && !slices.ContainsFunc(strings.Fields(strings.ToLower(attrs["rel"])), func(rel string) bool {
		return slices.Contains(loadingRels, rel)
	}) {
		return found
	}

	for _, name := range loadingAttrs[token.Data] {
		urls := []string{attrs[name]}
		if strings.HasSuffix(name, "srcset") {
			// Candidates are separated by commas, each a URL that can be
			// followed by a size. Splitting on both also yields sizes, but
			// they aren't mistaken for URLs with a host.
			urls = strings.FieldsFunc(attrs[name], func(r rune) bool { return r == ',' || strings.ContainsRune(" \t\r\n\f", r) })
		}
		for _, u := range urls {
			if isThirdParty(u) {
				found = append(found, u)
			}
		}
	}
	return found
}

var (
	cssCommentRE = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssURLRE     = regexp.MustCompile(`(?i)(?:url\(\s*["']?|@import\s+["'])([^"')]+)`)

	// Matches a literal URL that's given to something that loads it.
	jsURLRE = regexp.MustCompile("(?:" +
		`\.(?:src|srcset|poster)\s*=` +
		`|setAttribute\(\s*["'](?:src|srcset|poster)["']\s*,` +
		`|\b(?:fetch|import|importScripts|sendBeacon|EventSource|Image|WebSocket|Worker)\(` +
		`|\bopen\(\s*["'][A-Z]+["']\s*,` + // XMLHttpRequest
		`|\b(?:from|import)\b` +
		")\\s*[\"'`]([^\"'`]+)")
)

func thirdPartyInCSS(css string) []string {
	return thirdPartyMatches(cssURLRE, cssCommentRE.ReplaceAllString(css, ""))
}

func thirdPartyInJS(js string) []string {
	return thirdPartyMatches(jsURLRE, js)
}

func thirdPartyMatches(re *regexp.Regexp, s string) []string {
	var found []string
	for _, match := range re.FindAllStringSubmatch(s, -1) {
		if isThirdParty(match[1]) {
			found = append(found, strings.TrimSpace(match[1]))
		}
	}
	return found
}

// isThirdParty returns whether a URL is on another domain. Relative URLs and
// ones without a host, like `data:`, aren't.
func isThirdParty(rawURL string) bool {
	rawURL = strings.TrimSpace(rawURL)
	u, err := url.Parse(rawURL)
	if err != nil {
		// Browsers accept some URLs that Go doesn't, so don't let one by.
		return strings.Contains(rawURL, "//")
	}
	host := strings.ToLower(u.Hostname())
	return host != "" && host != firstPartyDomain && !strings.HasSuffix(host, "."+firstPartyDomain)
}
