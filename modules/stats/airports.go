package stats

import (
	"cmp"
	_ "embed"
	"encoding/csv"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
)

// airportsCSV are the world's large airports from OurAirports
// (https://ourairports.com/data/, public domain), which CloudFront names its
// edge locations after, plus a few smaller ones that it uses. Cities are
// where people would say an airport is, like "Tokyo" for NRT.
//
//go:embed airports.csv
var airportsCSV string

// Airport is where an edge location is.
type Airport struct {
	City      string
	Latitude  float64
	Longitude float64
}

var loadAirports = sync.OnceValues(func() (map[string]Airport, error) {
	records, err := csv.NewReader(strings.NewReader(airportsCSV)).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("error reading airports: %w", err)
	}
	airports := make(map[string]Airport, len(records))
	for _, record := range records[1:] {
		latitude, latErr := strconv.ParseFloat(record[2], 64)
		longitude, lonErr := strconv.ParseFloat(record[3], 64)
		if err := cmp.Or(latErr, lonErr); err != nil {
			return nil, fmt.Errorf("error reading airport %q: %w", record[0], err)
		}
		airports[record[0]] = Airport{City: record[1], Latitude: latitude, Longitude: longitude}
	}
	return airports, nil
})

// LookupAirport finds an edge location's airport by its code, like "SEA".
func LookupAirport(code string) (Airport, bool) {
	airports, err := loadAirports()
	if err != nil {
		return Airport{}, false
	}
	airport, ok := airports[code]
	return airport, ok
}

// MapPosition is where an airport is on the map in
// views/stats/_land.tmpl.html, which is 1000 wide and 440 tall. It's an Equal
// Earth projection (https://en.wikipedia.org/wiki/Equal_Earth_projection) with
// its top at 84 degrees north, so the outline and this have to change
// together.
func (a Airport) MapPosition() (float64, float64) {
	var (
		maxX, _ = equalEarth(0, 180)
		_, top  = equalEarth(84, 0)
		x, y    = equalEarth(a.Latitude, a.Longitude)
		scale   = 500 / maxX
	)
	return (x + maxX) * scale, (top - y) * scale
}

func equalEarth(latitude, longitude float64) (float64, float64) {
	const a1, a2, a3, a4 = 1.340264, -0.081106, 0.000893, 0.003796
	var (
		theta  = math.Asin(math.Sqrt(3) / 2 * math.Sin(latitude*math.Pi/180))
		theta2 = theta * theta
		theta6 = theta2 * theta2 * theta2
		x      = 2 * math.Sqrt(3) * longitude * math.Pi / 180 * math.Cos(theta) /
			(3 * (9*a4*theta6*theta2 + 7*a3*theta6 + 3*a2*theta2 + a1))
		y = theta * (a4*theta6*theta2 + a3*theta6 + a2*theta2 + a1)
	)
	return x, y
}
