package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/aymerick/douceur/inliner"

	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/common"
	"github.com/brandur/sorg/internal/newsletter"
)

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Public
//
//
//
//////////////////////////////////////////////////////////////////////////////

func sendNewsletter(c *builder.Context, source string, live, staging bool) {
	ctx := context.Background()

	if err := renderAndSend(ctx, c, source, live, staging); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Types
//
//
//
//////////////////////////////////////////////////////////////////////////////

// Contains some metadata for a newsletter around email addresses, paths, etc.
type newsletterInfo struct {
	ContentDir         string
	ContentDirDrafts   string
	MailAddress        string
	MailAddressStaging string
	TitleFormat        string
	View               string
}

//////////////////////////////////////////////////////////////////////////////
//
//
//
// Private
//
//
//
//////////////////////////////////////////////////////////////////////////////

const (
	mailDomain     = "list.brandur.org"
	replyToAddress = "brandur@brandur.org"
	testAddress    = replyToAddress
)

var (
	// Metadata for the Nanoglyph newsletter.
	newsletterInfoNanoglyphs = &newsletterInfo{
		ContentDir:         "./content/nanoglyphs",
		ContentDirDrafts:   "./content/nanoglyphs-drafts",
		MailAddress:        "nanoglyph@" + mailDomain,
		MailAddressStaging: "nanoglyph-staging@" + mailDomain,
		TitleFormat:        "ⓝ Nanoglyph %s — %s",
		View:               common.ViewsDir + "/nanoglyphs/show.tmpl.html",
	}

	// Metadata for the Passages & Glass newsletter.
	newsletterInfoPassages = &newsletterInfo{
		ContentDir:         "./content/passages",
		ContentDirDrafts:   "./content/passages-drafts",
		MailAddress:        "passages@" + mailDomain,
		MailAddressStaging: "passages-staging@" + mailDomain,
		TitleFormat:        "Passages & Glass %s — %s",
		View:               common.ViewsDir + "/passages/show.tmpl.html",
	}

	// All infos combined into a slice.
	newsletterInfos = []*newsletterInfo{
		newsletterInfoNanoglyphs,
		newsletterInfoPassages,
	}
)

// Matches a known newsletter based on the path to the source file. The second
// return argument is true if the source is a draft.
func matchNewsletter(source string) (*newsletterInfo, bool) {
	source = filepath.Clean(source)

	for _, info := range newsletterInfos {
		{
			dir := filepath.Clean(info.ContentDirDrafts)
			if strings.HasPrefix(source, dir) {
				return info, true
			}
		}

		{
			dir := filepath.Clean(info.ContentDir)
			if strings.HasPrefix(source, dir) {
				return info, false
			}
		}
	}
	return nil, false
}

func renderAndSend(ctx context.Context, c *builder.Context, source string, live, staging bool) error {
	if conf.MailgunAPIKey == "" {
		return errors.New(
			"MAILGUN_API_KEY must be configured in the environment")
	}

	newsletterInfo, draft := matchNewsletter(source)
	if newsletterInfo == nil {
		return fmt.Errorf("'%s' does not appear to be a known newsletter (check its path)",
			source)
	}

	if live && draft {
		return errors.New("refusing to send a draft newsletter to a live list")
	}

	dir := filepath.Dir(source)
	name := filepath.Base(source)

	issue, err := newsletter.Render(dir, name, conf.AbsoluteURL, true)
	if err != nil {
		return err
	}

	locals := map[string]any{
		"InEmail":   true,
		"Issue":     issue,
		"Title":     issue.Title,
		"URLPrefix": conf.AbsoluteURL,
	}

	var (
		b            bytes.Buffer
		dependencies = NewDependencyRegistry()
	)

	err = dependencies.renderGoTemplateWriter(ctx, c, newsletterInfo.View, &b, locals)
	if err != nil {
		return err
	}

	html, err := inliner.Inline(b.String())
	if err != nil {
		return fmt.Errorf("error inlining CSS: %w", err)
	}

	var recipient string
	switch {
	case live:
		recipient = newsletterInfo.MailAddress
	case staging:
		recipient = newsletterInfo.MailAddressStaging
	default:
		recipient = testAddress
	}

	resp, err := sendMailgun(ctx, mailgunAPIBase, conf.MailgunAPIKey, mailDomain, &mailgunMessage{
		From:    "Brandur <" + newsletterInfo.MailAddress + ">",
		HTML:    html,
		ReplyTo: replyToAddress,
		Subject: fmt.Sprintf(newsletterInfo.TitleFormat, issue.Number, issue.Title),
		Text:    plainTextFootnotes(issue.ContentRaw),
		To:      recipient,
	})
	if err != nil {
		return fmt.Errorf("error sending email: %w", err)
	}

	c.Log.Infof(`Sent to: %s (response: "%s")`, recipient, resp)
	return nil
}

var (
	footnoteDefinitionRE = regexp.MustCompile(`(?m)^\[\^([^\]\s]+)\]:`)
	footnoteReferenceRE  = regexp.MustCompile(`\[\^([^\]\s]+)\]`)
)

// plainTextFootnotes makes the footnotes in an issue's Markdown, which is sent
// as the plain text version of its email, read as `[1]` instead of `[^1]`.
func plainTextFootnotes(markdown string) string {
	markdown = footnoteDefinitionRE.ReplaceAllString(markdown, "[$1]")
	return footnoteReferenceRE.ReplaceAllString(markdown, "[$1]")
}
