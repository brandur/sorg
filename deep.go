package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/brandur/sorg/internal/builder"
	"github.com/brandur/sorg/internal/common"
	"github.com/brandur/sorg/internal/fileutil"
	"github.com/brandur/sorg/internal/newsletter"
	"github.com/brandur/sorg/internal/templatefuncs"
)

// deepKinds are the ways that /deep lays out a zone.
var deepKinds = map[string]struct{}{
	"night":  {}, // one picture with numbers on it, and a porthole for each specimen
	"people": {},
	"plates": {},
	"scale":  {}, // everyone with a length from the other zones, next to each other
	"slides": {}, // small, and as if they're under a microscope
}

// deep is /deep, a gallery of all of the Soundings theme's art. It's
// read from content/deep/_meta.toml.
type deep struct {
	Zones []*deepZone `toml:"zones" validate:"required,dive"`

	// NumSightings is how many times anyone's been seen beside a piece.
	NumSightings int `toml:"-" validate:"-"`

	// Scaled are specimens that are to scale next to each other, and ScaledSmall are
	// those in a row under them, because they're too small to have a place.
	Scaled      []*deepSpecimen `toml:"-" validate:"-"`
	ScaledSmall []*deepSpecimen `toml:"-" validate:"-"`

	// Specimens is all of them, in order.
	Specimens []*deepSpecimen `toml:"-" validate:"-"`
}

type deepZone struct {
	Depth     string          `toml:"depth"     validate:"required"`
	ID        string          `toml:"id"        validate:"required"`
	Intro     string          `toml:"intro"     validate:"required"`
	Kind      string          `toml:"kind"      validate:"required"`
	Specimens []*deepSpecimen `toml:"specimens" validate:"omitempty,dive"`
	Title     string          `toml:"title"     validate:"required"`
}

type deepSpecimen struct {
	Alt    string `toml:"alt"`
	Art    string `toml:"art"    validate:"required"`
	Depth  string `toml:"depth"`
	Height int    `toml:"height" validate:"required"`

	// Large is how wide its larger picture is, or zero if it has none.
	Large int `toml:"large"`

	Latin  string  `toml:"latin"  validate:"required"`
	Meters float64 `toml:"meters"`
	Name   string  `toml:"name"   validate:"required"`
	Note   string  `toml:"note"   validate:"required"`

	// Posts are where it's always found, as names and URLs.
	Posts [][2]string `toml:"posts"`

	Shape string `toml:"shape"`
	Size  string `toml:"size"  validate:"required"`
	Small bool   `toml:"small"`

	// Spot is where it is in a picture of more than it: fractions of its width and
	// height, and how many times larger to show it.
	Spot  []float64 `toml:"spot"`
	Width int       `toml:"width" validate:"required"`
	X     float64   `toml:"x"`
	Y     float64   `toml:"y"`

	// Number is its number in the inventory, from 1.
	Number int `toml:"-" validate:"-"`

	// Sightings is how many pieces with a date it's beside, and Latest is the newest.
	Latest    *deepSighting `toml:"-" validate:"-"`
	Sightings int           `toml:"-" validate:"-"`
}

// Anchor is its ID on the page.
func (s *deepSpecimen) Anchor() string { return fmt.Sprintf("no-%d", s.Number) }

// deepSighting is something with a date, which has someone beside it.
type deepSighting struct {
	PublishedAt time.Time
	Title       string
	URL         string
}

// readDeep reads the inventory, and numbers it.
func readDeep(source string) (*deep, error) {
	var o deep
	if err := fileutil.ParseTOMLFile(source, &o); err != nil {
		return nil, err
	}
	if err := validateStruct(&o); err != nil {
		return nil, fmt.Errorf("error validating deep: %w", err)
	}

	for _, zone := range o.Zones {
		if _, ok := deepKinds[zone.Kind]; !ok {
			return nil, fmt.Errorf("unknown kind of zone %q: %s", zone.Kind, zone.ID)
		}
		for _, s := range zone.Specimens {
			if zone.Kind == "night" && len(s.Spot) != 3 {
				return nil, errors.New("specimen needs a spot with x, y, and zoom: " + s.Name)
			}

			o.Specimens = append(o.Specimens, s)
			s.Number = len(o.Specimens)
			switch {
			case s.Meters == 0:
			case s.X > 0:
				o.Scaled = append(o.Scaled, s)
			default:
				o.ScaledSmall = append(o.ScaledSmall, s)
			}
		}
	}
	return &o, nil
}

// count adds who's been seen beside what.
func (o *deep) count(depths *soundingsDepths, sightings []*deepSighting) {
	byArt := make(map[string]*deepSpecimen, len(o.Specimens))
	for _, s := range o.Specimens {
		byArt[s.Art] = s
	}
	for _, sighting := range sightings {
		s, ok := byArt[depths.creature(sighting.PublishedAt)]
		if !ok {
			continue // a test checks that they're all there
		}
		o.NumSightings++
		s.Sightings++
		if s.Latest == nil || sighting.PublishedAt.After(s.Latest.PublishedAt) {
			s.Latest = sighting
		}
	}
}

func renderDeep(ctx context.Context, c *builder.Context, depths func() (*soundingsDepths, error),
	articles []*Article, atoms []*Atom, fragments []*Fragment, nanoglyphs, passages []*newsletter.Issue,
	contentChanged bool,
) (bool, error) {
	var (
		source     = c.SourceDir + "/content/deep/_meta.toml"
		sourceTmpl = common.ViewsDir + "/themes/soundings/deep.tmpl.html"
	)

	sourceChanged := c.Changed(source)
	viewsChanged := viewChanged(c, sourceTmpl)
	if !contentChanged && !sourceChanged && !viewsChanged {
		return false, nil
	}

	inventory, err := readDeep(source)
	if err != nil {
		return true, err
	}
	soundings, err := depths()
	if err != nil {
		return true, err
	}

	// Everything that has views/_soundings_creature.tmpl.html beside it.
	var sightings []*deepSighting
	add := func(isDraft bool, publishedAt time.Time, title, url string) {
		if isDraft {
			return
		}
		// Like on /soundings, code in a title isn't set as code.
		title = strings.ReplaceAll(templatefuncs.SmartQuotes(title), "`", "")
		sightings = append(sightings, &deepSighting{PublishedAt: publishedAt, Title: title, URL: url})
	}
	for _, a := range articles {
		add(a.Draft, a.PublishedAt, a.Title, "/"+a.Slug)
	}
	for _, a := range atoms {
		title := "Atom of " + a.PublishedAt.In(templatefuncs.LocalLocation).Format("January 2, 2006")
		if a.Title != nil {
			title = *a.Title
		}
		add(false, a.PublishedAt, title, "/atoms/"+a.Slug)
	}
	for _, f := range fragments {
		add(f.Draft, f.PublishedAt, f.Title, "/fragments/"+f.Slug)
	}
	for _, n := range nanoglyphs {
		add(n.Draft, n.PublishedAt, n.Title, "/nanoglyphs/"+n.Slug)
	}
	for _, p := range passages {
		add(p.Draft, p.PublishedAt, p.Title, "/passages/"+p.Slug)
	}
	inventory.count(soundings, sightings)

	return true, dependencies.renderGoTemplate(ctx, c, sourceTmpl,
		path.Join(c.TargetDir, "deep"), getLocals(map[string]any{
			"Inventory": inventory,
			"TwitterCard": &twitterCard{
				Title:       "The Deep",
				Description: "A specimen inventory of everyone in the ocean, from the surface to the sea floor.",
				ImageURL:    "/assets/images/themes/soundings/card-2@2x.jpg",
			},
		}))
}
