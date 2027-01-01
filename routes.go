package main

import (
	"fmt"

	"github.com/brandur/sorg/internal/fileutil"
)

// routesFile has the lines that pieces of writing are stops on.
const routesFile = "content/routes.toml"

// readingRoute is a line of writing to be read in order, which is shown on each
// of its stops in the Night Service theme. See docs/themes.md.
type readingRoute struct {
	Name  string       `toml:"name"`
	Stops []*routeStop `toml:"stops"`
}

// routeStop is a piece of writing on a route.
type routeStop struct {
	Path  string `toml:"path"`
	Title string `toml:"title"`
	Year  int    `toml:"year"`

	// Names of the other routes that it's also on.
	Connections []string `toml:"-"`
}

// routeView is a route as it's seen from one of its stops.
type routeView struct {
	Name     string
	Stops    []*routeStop
	Current  *routeStop
	Previous *routeStop // nil at the start
	Next     *routeStop // nil at the end
}

// loadRoutes reads and checks routes.
func loadRoutes(source string) ([]*readingRoute, error) {
	var file struct {
		Routes []*readingRoute `toml:"routes"`
	}
	if err := fileutil.ParseTOMLFile(source, &file); err != nil {
		return nil, err
	}

	lines := make(map[string][]string)
	for _, route := range file.Routes {
		if route.Name == "" {
			return nil, fmt.Errorf("route without a name in %q", source)
		}
		if len(route.Stops) < 2 {
			return nil, fmt.Errorf("route %q needs at least two stops", route.Name)
		}

		seen := make(map[string]struct{}, len(route.Stops))
		for _, stop := range route.Stops {
			if stop.Path == "" || stop.Title == "" || stop.Year == 0 {
				return nil, fmt.Errorf("stop on route %q needs a path, title, and year: %+v", route.Name, *stop)
			}
			if _, ok := seen[stop.Path]; ok {
				return nil, fmt.Errorf("route %q stops at %q twice", route.Name, stop.Path)
			}
			seen[stop.Path] = struct{}{}
			lines[stop.Path] = append(lines[stop.Path], route.Name)
		}
	}

	for _, route := range file.Routes {
		for _, stop := range route.Stops {
			for _, name := range lines[stop.Path] {
				if name != route.Name {
					stop.Connections = append(stop.Connections, name)
				}
			}
		}
	}

	return file.Routes, nil
}

// routesThrough returns each of routes that stops at a path, as seen from there.
func routesThrough(routes []*readingRoute, path string) []*routeView {
	var views []*routeView
	for _, route := range routes {
		for i, stop := range route.Stops {
			if stop.Path != path {
				continue
			}

			view := &routeView{Name: route.Name, Stops: route.Stops, Current: stop}
			if i > 0 {
				view.Previous = route.Stops[i-1]
			}
			if i < len(route.Stops)-1 {
				view.Next = route.Stops[i+1]
			}
			views = append(views, view)
		}
	}
	return views
}
